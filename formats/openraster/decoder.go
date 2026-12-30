package openraster

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"path"
	"strings"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/zippreview"
)

// Decoder reads PNG-backed OpenRaster documents and their rendered canvas.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return format }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(true),
		SupportsEmbeddedPreview: new(true),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: format, Description: "OpenRaster layered image", Extensions: []string{".ora"}, MimeTypes: []string{mimeType},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }

func (d Decoder) MatchSignature(data []byte) bool {
	if !d.MatchReaderAtPrefix(data) || len(data) > imagelimit.MaxBytes {
		return false
	}
	r := bytes.NewReader(data)
	if hasMIMEPrefix(r) {
		return true
	}
	_, err := openArchive(r, int64(len(data)))
	return err == nil
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	img, _, err := d.DecodeReaderAt(bytes.NewReader(data), int64(len(data)))
	return img, err
}

func (Decoder) DecodeReaderAt(r io.ReaderAt, size int64) (*picsetgo.Image, bool, error) {
	z, err := openArchive(r, size)
	if err != nil {
		return nil, hasMIMEPrefix(r), err
	}
	img, err := decodeDocument(z, picsetgo.DecodeLimits{})
	return img, true, err
}

// Decode reads an OpenRaster document as a *picsetgo.Image. Seekable ReaderAt
// sources use the ZIP directory directly. The caller owns the reader.
func Decode(r io.Reader) (image.Image, error) {
	section, err := imagelimit.InputSection(r)
	if err != nil {
		return nil, err
	}
	d := Decoder{}
	var img *picsetgo.Image
	if section != nil {
		img, _, err = d.DecodeReaderAt(section, section.Size())
	} else {
		var data []byte
		data, err = imagelimit.ReadInput(r)
		if err == nil {
			img, err = d.Decode(data)
		}
	}
	if err != nil {
		return nil, &picsetgo.DecodeError{Format: format, Err: err}
	}
	return img, nil
}

func (Decoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	z, err := openArchive(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	return decodeDocument(z, limits)
}

func decodeDocument(z *zip.Reader, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	members, manifest, err := readManifest(z)
	if err != nil {
		return nil, err
	}
	canvas := image.Rect(0, 0, manifest.Width, manifest.Height)
	if err := imagelimit.Dimensions(manifest.Width, manifest.Height); err != nil {
		return nil, err
	}
	img := &picsetgo.Image{
		Format: format, Meta: map[string]any{"width": manifest.Width, "height": manifest.Height},
	}
	load := layerLoader{members: members, loaded: make(map[string]image.Image), limits: limits, remaining: imagelimit.MaxBytes, workspace: imagelimit.MaxBytes}
	if limits.MaxDecodedBytes > 0 {
		load.remaining = min(load.remaining, limits.MaxDecodedBytes)
	}
	if merged := members[mergedName]; merged != nil {
		img.Image, err = load.readPNG(merged, canvas.Size())
		if err != nil {
			if errors.Is(err, picsetgo.ErrDecodeLimit) {
				return nil, err
			}
			img.Warnings = append(img.Warnings, fmt.Sprintf("%s ignored: %v", mergedName, err))
		}
	}
	// Reserve the reconstructed canvas before expanding any layer.
	compositeBytes := 0
	if img.Image == nil {
		if err := limits.CheckRaster(canvas.Dx(), canvas.Dy(), 8); err != nil {
			return nil, err
		}
		compositeBytes = canvas.Dx() * canvas.Dy() * 8
		load.remaining -= compositeBytes
	}
	layers, err := load.layers(manifest.Roots[0].Nodes, 0)
	if err != nil {
		if img.Image != nil && errors.Is(err, errUnsupportedLayer) {
			img.Warnings = append(img.Warnings, err.Error()+"; using the saved canvas")
			return img, nil
		}
		return nil, err
	}
	img.Hardware = &Document{Name: manifest.Name, XRes: manifest.XRes, YRes: manifest.YRes, Layers: layers}
	if img.Image == nil {
		img.Image, err = renderCanvas(canvas, layers, load.remaining+compositeBytes)
		if err != nil {
			return nil, err
		}
		img.Warnings = append(img.Warnings, "OpenRaster canvas reconstructed from layers")
	}
	return img, nil
}

type layerLoader struct {
	members   map[string]*zip.File
	loaded    map[string]image.Image
	limits    picsetgo.DecodeLimits
	remaining int
	workspace int // Global PNG ceiling includes transient scanlines.
}

func (l *layerLoader) layers(nodes []nodeXML, depth int) ([]Layer, error) {
	if depth >= maxStackDepth {
		return nil, errors.New("OpenRaster layer groups are nested too deeply")
	}
	layers := make([]Layer, 0, len(nodes))
	for _, node := range nodes {
		layer, err := node.layer()
		if err != nil {
			return nil, err
		}
		if node.XMLName.Local == "stack" {
			layer.Layers, err = l.layers(node.Nodes, depth+1)
		} else {
			layer.Image, err = l.layerPNG(node.Source)
		}
		if err != nil {
			return nil, err
		}
		layers = append(layers, layer)
	}
	return layers, nil
}

func (l *layerLoader) layerPNG(source string) (image.Image, error) {
	if source == "" {
		return nil, errors.New("OpenRaster layer is missing its source")
	}
	file := l.members[source]
	if file == nil {
		return nil, fmt.Errorf("missing OpenRaster layer source %q", source)
	}
	if strings.EqualFold(path.Ext(source), ".svg") {
		return nil, fmt.Errorf("%w source %q", errUnsupportedLayer, source)
	}
	if pixels := l.loaded[source]; pixels != nil {
		return pixels, nil
	}
	pixels, err := l.readPNG(file, image.Point{})
	if err == nil {
		l.loaded[source] = pixels
	}
	return pixels, err
}

func (l *layerLoader) readPNG(file *zip.File, expected image.Point) (image.Image, error) {
	img, err := l.decodePNG(file, expected)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file.Name, err)
	}
	return img, nil
}

func (l *layerLoader) decodePNG(file *zip.File, expected image.Point) (image.Image, error) {
	if file.UncompressedSize64 > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	r, err := file.Open()
	if err != nil {
		return nil, err
	}
	cfg, err := png.DecodeConfig(r)
	r.Close()
	if err != nil {
		return nil, err
	}
	if expected != (image.Point{}) && image.Pt(cfg.Width, cfg.Height) != expected {
		return nil, errors.New("PNG dimensions do not match OpenRaster canvas")
	}
	pixels, err := imagelimit.PixelCount(cfg.Width, cfg.Height)
	if err != nil {
		return nil, err
	}
	stride := 4
	switch cfg.ColorModel {
	case color.Gray16Model, color.RGBA64Model, color.NRGBA64Model:
		stride = 8
	default:
		if _, ok := cfg.ColorModel.(color.Palette); ok {
			stride = 1
		}
	}
	if err := l.limits.CheckRaster(cfg.Width, cfg.Height, stride); err != nil {
		return nil, err
	}
	// Reserve decoded pixels and temporary PNG scanlines before allocating.
	if needed, err := imagelimit.Bytes(pixels+2*cfg.Width, stride); err != nil || needed > l.workspace || pixels*stride > l.remaining {
		return nil, fmt.Errorf("OpenRaster decoded images exceed the memory limit: %w", picsetgo.ErrDecodeLimit)
	}
	r, err = file.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	img, err := png.Decode(r)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(io.Discard, r); err != nil {
		return nil, err
	}
	l.remaining -= pixels * stride
	l.workspace -= pixels * stride
	return img, nil
}

func readManifest(z *zip.Reader) (map[string]*zip.File, documentXML, error) {
	members, err := archiveMembers(z)
	if err != nil {
		return nil, documentXML{}, err
	}
	stack := members[stackName]
	if stack == nil {
		return nil, documentXML{}, errors.New("OpenRaster archive is missing stack.xml")
	}
	raw, err := readMember(stack, maxStackBytes)
	if err != nil {
		return nil, documentXML{}, fmt.Errorf("%s: %w", stackName, err)
	}
	var manifest documentXML
	if err := xml.Unmarshal(raw, &manifest); err != nil {
		return nil, documentXML{}, fmt.Errorf("%s: %w", stackName, err)
	}
	if len(manifest.Roots) != 1 {
		return nil, documentXML{}, errors.New("OpenRaster image must have one root stack")
	}
	return members, manifest, nil
}

func (Decoder) PreviewCanvas(data []byte) (*zip.File, image.Point, error) {
	z, err := openArchive(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, image.Point{}, err
	}
	members, manifest, err := readManifest(z)
	if err != nil {
		return nil, image.Point{}, err
	}
	if manifest.Width <= 0 || manifest.Height <= 0 {
		return nil, image.Point{}, errors.New("invalid OpenRaster dimensions")
	}
	return members[mergedName], image.Pt(manifest.Width, manifest.Height), nil
}

func (d Decoder) ImageConfig(data []byte) (image.Config, error) {
	_, size, err := d.PreviewCanvas(data)
	return image.Config{Width: size.X, Height: size.Y}, err
}

func (d Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	z, err := openArchive(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	members, doc, err := readManifest(z)
	if err != nil {
		return nil, err
	}
	out := []picsetgo.CollectionEntry{{Info: picsetgo.EntryInfo{Kind: picsetgo.EntryImage, Name: doc.Name, Width: doc.Width, Height: doc.Height}}}
	if file := members[mergedName]; file != nil {
		out[0].Decode = func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
			load := layerLoader{limits: l, remaining: imagelimit.MaxBytes, workspace: imagelimit.MaxBytes}
			pixels, err := load.readPNG(file, image.Pt(doc.Width, doc.Height))
			if err != nil {
				return d.DecodeLimited(data, l)
			}
			return &picsetgo.Image{Image: pixels, Format: format}, nil
		}
	}
	sizes := make(map[*zip.File]image.Point)
	var walk func([]nodeXML, int, int, int) error
	walk = func(nodes []nodeXML, depth, x, y int) error {
		if depth >= maxStackDepth {
			return picsetgo.ErrDecodeLimit
		}
		for _, n := range nodes {
			xx, yy := x+int(n.X), y+int(n.Y)
			if n.XMLName.Local == "stack" {
				if err := walk(n.Nodes, depth+1, xx, yy); err != nil {
					return err
				}
				continue
			}
			if len(out) == picsetgo.MaxCollectionEntries {
				return picsetgo.ErrDecodeLimit
			}
			file := members[n.Source]
			if file == nil || file.UncompressedSize64 > imagelimit.MaxBytes {
				return fmt.Errorf("invalid layer %q", n.Source)
			}
			size, known := sizes[file]
			if !known {
				r, err := file.Open()
				if err != nil {
					return err
				}
				var header [33]byte
				_, err = io.ReadFull(r, header[:])
				r.Close()
				if err != nil {
					return err
				}
				if string(header[:8]) != "\x89PNG\r\n\x1a\n" || string(header[12:16]) != "IHDR" {
					return errors.New("invalid layer PNG")
				}
				size = image.Pt(int(binary.BigEndian.Uint32(header[16:])), int(binary.BigEndian.Uint32(header[20:])))
				if size.X <= 0 || size.Y <= 0 {
					return errors.New("invalid layer dimensions")
				}
				sizes[file] = size
			}
			info := picsetgo.EntryInfo{Kind: picsetgo.EntryLayer, Width: size.X, Height: size.Y, Name: n.Name, SourceIndex: len(out) - 1, X: xx, Y: yy}
			out = append(out, picsetgo.CollectionEntry{Info: info, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
				load := layerLoader{limits: l, remaining: imagelimit.MaxBytes, workspace: imagelimit.MaxBytes}
				pixels, err := load.readPNG(file, size)
				if err != nil {
					return nil, err
				}
				return &picsetgo.Image{Image: pixels, Format: format, Meta: map[string]any{"name": n.Name, "x": xx, "y": yy}}, nil
			}})
		}
		return nil
	}
	if err := walk(doc.Roots[0].Nodes, 0, 0, 0); err != nil {
		return nil, err
	}
	return zippreview.AppendThumbnail(out, members[thumbnailName], format), nil
}
