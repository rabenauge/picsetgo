// Package psd imports the saved composite image of Photoshop PSD and PSB documents.
// For document-level metadata edits that preserve layers, see
// [github.com/rabenauge/picsetgo/metadata/psd].
package psd

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type Decoder struct{}

func init() {
	picsetgo.Register(Decoder{})
	image.RegisterFormat("psd", "8BPS", Decode, DecodeConfig)
}

func (Decoder) Format() string { return "psd" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 32, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(true),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(true),
	}
}

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: d.Format(), Description: "Adobe Photoshop document (saved composite)",
		Extensions: []string{".psd", ".psb"}, MimeTypes: []string{"image/vnd.adobe.photoshop"},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }

func (Decoder) MatchSignature(data []byte) bool {
	return bytes.HasPrefix(data, []byte("8BPS"))
}

// ErrNoComposite indicates that the document has no usable full-resolution composite.
var ErrNoComposite = errors.New("psd: document has no usable saved composite image")

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeReader(bytes.NewReader(data))
}

func (Decoder) DecodeReader(r io.Reader) (*picsetgo.Image, error) {
	return DecodeContext(context.Background(), r)
}

// Decode reads the saved composite. The caller retains ownership of the reader.
func Decode(r io.Reader) (image.Image, error) {
	img, err := (Decoder{}).DecodeReader(r)
	if err != nil {
		return nil, err
	}
	return img.Image, nil
}

// DecodeContext reads a composite, checking cancellation between reads and rows.
func DecodeContext(ctx context.Context, r io.Reader) (*picsetgo.Image, error) {
	c, err := openCursor(ctx, r)
	if err != nil {
		return nil, err
	}
	d, err := readDocument(c, forComposite)
	if err != nil {
		return nil, err
	}
	compression, err := d.readCompression(c)
	if err != nil {
		return nil, err
	}
	keep := max(d.colors, d.alphaIndex+1)
	rowBytes := (d.h.width*d.h.depth + 7) / 8
	raw, err := imagelimit.Bytes(rowBytes, d.h.height, d.h.channels)
	if err != nil {
		return nil, err
	}
	if compression == 0 && int64(raw) > c.remaining() {
		return nil, fmt.Errorf("%w: short raw raster", ErrNoComposite)
	}
	if err = d.checkWorkspace(rowBytes, keep, compression); err != nil {
		return nil, err
	}
	planes, err := readPlanes(c, d.h, compression, keep)
	if err != nil {
		return nil, fmt.Errorf("psd composite: %w", err)
	}
	if d.alphaIndex >= 0 {
		planes = append(planes[:d.colors], planes[d.alphaIndex])
	}
	if omitted := d.h.channels - len(planes); omitted > 0 {
		d.meta["omittedChannels"] = omitted
	}
	img, warnings, err := render(d.h, planes, d.palette, d.alphaIndex >= 0)
	if err != nil {
		return nil, err
	}
	// readPlanes verified EOF at the composite boundary. On a pipe the
	// boundary can also be the input cap, so probe the underlying reader.
	if !c.knownSize && c.remaining() == 0 {
		var extra [1]byte
		n, err := c.input.Reader.Read(extra[:])
		if n > 0 {
			return nil, imagelimit.ErrInputTooLarge
		}
		if err == nil {
			return nil, io.ErrNoProgress
		}
		if err != io.EOF {
			return nil, err
		}
	}
	if d.meta["metadataOmitted"] == true {
		warnings = append(warnings, "Optional Photoshop metadata exceeded the retention limit.")
	}
	if _, ok := d.meta["iccProfile"]; ok {
		warnings = append(warnings, "Embedded ICC profile retained without a color transform.")
	}
	d.meta["hasComposite"] = true
	return &picsetgo.Image{Image: img, Format: "psd", Meta: d.meta, Warnings: warnings}, nil
}

// DecodeConfig inspects the document without decompressing the composite.
func DecodeConfig(r io.Reader) (image.Config, error) {
	c, err := openCursor(context.Background(), r)
	if err != nil {
		return image.Config{}, err
	}
	d, err := readDocument(c, forConfig)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: d.h.width, Height: d.h.height, ColorModel: modelFor(d.h, d.palette, d.alphaIndex >= 0)}, nil
}

// DecodeMetadata reads document metadata and the composite compression ID.
// hasRealMergedData, when present, is the writer's declaration. A successful
// full Decode also sets hasComposite after verifying the raster.
func DecodeMetadata(r io.Reader) (map[string]any, error) {
	c, err := openCursor(context.Background(), r)
	if err != nil {
		return nil, err
	}
	d, err := readDocument(c, forMetadata)
	if err != nil {
		return nil, err
	}
	if _, err = d.readCompression(c); err != nil {
		if !errors.Is(err, ErrNoComposite) {
			return nil, err
		}
		d.meta["hasComposite"] = false
	}
	return d.meta, nil
}

// DecodeThumbnail reads only the document header and image resources. Call Decode
// separately when ErrNoThumbnail is returned and a full-size fallback is wanted.
func DecodeThumbnail(r io.Reader) (image.Image, error) {
	c, err := openCursor(context.Background(), r)
	if err != nil {
		return nil, err
	}
	d, err := readDocument(c, forThumbnail)
	if err != nil {
		return nil, err
	}
	if d.thumbnail == nil {
		return nil, ErrNoThumbnail
	}
	return d.thumbnail, nil
}

// DecodeReaderAt reads an explicitly sized region without changing the source position.
func (Decoder) DecodeReaderAt(r io.ReaderAt, size int64) (*picsetgo.Image, bool, error) {
	if r == nil || size < 0 {
		return nil, false, errors.New("psd: invalid input section")
	}
	var sig [4]byte
	n, err := r.ReadAt(sig[:], 0)
	if err != nil && err != io.EOF {
		return nil, false, err
	}
	if n != 4 || string(sig[:]) != "8BPS" {
		return nil, false, nil
	}
	img, err := (Decoder{}).DecodeReader(io.NewSectionReader(r, 0, size))
	return img, true, err
}

func (d Decoder) MatchReaderAtPrefix(prefix []byte) bool { return d.Match(prefix) }

type documentInfo struct {
	h                  header
	colors, alphaIndex int
	palette            color.Palette
	meta               map[string]any
	thumbnail          image.Image
}

func colorChannels(h header) (int, error) {
	switch h.mode {
	case modeBitmap:
		if h.depth == 1 && h.channels == 1 {
			return 1, nil
		}
	case modeGrayscale:
		if h.depth == 8 || h.depth == 16 || h.depth == 32 {
			return 1, nil
		}
	case modeIndexed, modeDuotone:
		if h.depth == 8 {
			return 1, nil
		}
	case modeRGB:
		if h.depth == 8 || h.depth == 16 || h.depth == 32 {
			return 3, nil
		}
	case modeCMYK:
		if h.depth == 8 || h.depth == 16 {
			return 4, nil
		}
	case modeLab:
		if h.depth == 8 || h.depth == 16 {
			return 3, nil
		}
	case modeMultichannel:
		return 0, errors.New("psd: unsupported Multichannel color mode")
	}
	return 0, fmt.Errorf("psd: unsupported color mode %d with depth %d and %d channels", h.mode, h.depth, h.channels)
}

type readPurpose int

const (
	forComposite readPurpose = iota
	forConfig
	forMetadata
	forThumbnail
	forCollection
)

func readDocument(c *cursor, purpose readPurpose) (documentInfo, error) {
	h, err := readHeader(c)
	d := documentInfo{h: h, alphaIndex: -1}
	if err != nil {
		return d, err
	}
	if purpose != forThumbnail {
		if err = imagelimit.Dimensions(h.width, h.height); err != nil {
			return d, err
		}
		if d.colors, err = colorChannels(h); err != nil {
			return d, err
		}
		if h.channels < d.colors {
			return d, errors.New("psd: missing color channels")
		}
	}
	d.meta = map[string]any{"width": h.width, "height": h.height, "version": h.version, "bitDepth": h.depth, "colorMode": h.mode, "channels": h.channels}
	n, err := c.length(false)
	if err != nil {
		return d, err
	}
	if h.mode == modeIndexed && purpose != forThumbnail {
		if n != 768 {
			return d, errors.New("psd: invalid indexed color table length")
		}
		var buf [768]byte
		if _, err := io.ReadFull(c, buf[:]); err != nil {
			return d, err
		}
		d.palette = make(color.Palette, 256)
		for i := range d.palette {
			d.palette[i] = color.NRGBA{buf[i], buf[256+i], buf[512+i], 255}
		}
	} else if err = c.skip(n); err != nil {
		return d, err
	}
	n, err = c.length(false)
	if err != nil {
		return d, err
	}
	block, err := c.section(n)
	if err != nil {
		return d, err
	}
	d.thumbnail, err = readResources(block, n, purpose == forThumbnail, d.meta, purpose == forConfig || purpose == forCollection)
	if err != nil || purpose == forThumbnail || purpose == forCollection {
		return d, err
	}
	if err = block.skip(block.remaining()); err != nil {
		return d, err
	}
	index, ok := d.meta["transparencyIndex"].(int)
	paletteAlpha := ok && index >= 0 && index < len(d.palette)
	if paletteAlpha {
		v := d.palette[index].(color.NRGBA)
		v.A = 0
		d.palette[index] = v
	}
	n, err = c.length(h.version == 2)
	if err != nil {
		return d, err
	}
	block, err = c.section(n)
	if err != nil {
		return d, err
	}
	count, merged, err := readLayerSummary(block, h)
	if err != nil {
		return d, err
	}
	d.meta["layerCount"] = count
	ids, _ := d.meta["alphaIdentifiers"].([]uint32)
	if merged && h.channels > d.colors {
		d.alphaIndex = d.colors
	} else if len(ids) <= h.channels-d.colors {
		for i, id := range ids {
			if id == 0 {
				if d.alphaIndex >= 0 {
					return d, errors.New("psd: conflicting composite transparency identifiers")
				}
				d.alphaIndex = h.channels - len(ids) + i
			}
		}
	}
	d.meta["transparency"] = d.alphaIndex >= 0 || paletteAlpha
	if d.alphaIndex >= 0 {
		d.meta["transparencyChannel"] = d.alphaIndex
	}
	return d, nil
}

func (d *documentInfo) readCompression(c *cursor) (int, error) {
	if real, ok := d.meta["hasRealMergedData"].(bool); ok && !real {
		return 0, ErrNoComposite
	}
	var b [2]byte
	if _, err := io.ReadFull(c, b[:]); err != nil {
		if err != io.EOF && err != io.ErrUnexpectedEOF {
			return 0, err
		}
		return 0, errors.Join(ErrNoComposite, err)
	}
	v := int(binary.BigEndian.Uint16(b[:]))
	if v > 3 {
		return 0, fmt.Errorf("psd: unsupported composite compression %d", v)
	}
	d.meta["compression"] = v
	return v, nil
}

func (d *documentInfo) checkWorkspace(rowBytes, keep, compression int) error {
	h := d.h
	planes, err := imagelimit.Bytes(rowBytes, h.height, keep)
	if err != nil {
		return err
	}
	// The renderer reuses float planes. Reserve the largest integer output
	// for its depth, and the compressed row table plus decoder work buffers.
	bpp := 4
	switch h.depth {
	case 1:
		bpp = 1
	case 16:
		bpp = 8
	case 32:
		bpp = 0
	}
	if d.alphaIndex < 0 && (h.mode == modeGrayscale || h.mode == modeIndexed || h.mode == modeDuotone) {
		bpp = 0
	}
	output, err := imagelimit.Bytes(h.width, h.height, bpp)
	if err != nil {
		return err
	}
	table := 0
	if compression == 1 {
		table, err = imagelimit.Bytes(h.channels, h.height, 2*h.version)
		if err != nil {
			return err
		}
	}
	metadata := 0
	for _, v := range d.meta {
		if blob, ok := v.([]byte); ok {
			metadata += len(blob)
		}
	}
	_, err = imagelimit.Add(planes, output, rowBytes, table, metadata, 128<<10)
	return err
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}

// PreviewSource prefers the composite when it fits. A large canvas
// may still carry an independently bounded resource thumbnail.
func (Decoder) PreviewSource(ctx context.Context, data []byte, o picsetgo.PreviewOptions) (*picsetgo.Image, error) {
	r := bytes.NewReader(data)
	cfg, err := DecodeConfig(r)
	r.Reset(data)
	if err == nil {
		err = o.Limits().CheckRaster(cfg.Width, cfg.Height, 8)
		if err == nil {
			return DecodeContext(ctx, r)
		}
	}
	c, openErr := openCursor(ctx, r)
	if openErr != nil {
		return nil, openErr
	}
	c.limits = o.Limits()
	doc, thumbErr := readDocument(c, forThumbnail)
	if thumbErr != nil {
		return nil, errors.Join(err, thumbErr)
	}
	if doc.thumbnail == nil {
		return nil, errors.Join(err, ErrNoThumbnail)
	}
	return &picsetgo.Image{Image: doc.thumbnail, Format: "psd", Warnings: []string{"Showing the embedded Photoshop preview."}}, nil
}

func (Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	c, err := openCursor(context.Background(), bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	d, err := readDocument(c, forCollection)
	if err != nil {
		return nil, err
	}
	entries := []picsetgo.CollectionEntry{{Info: picsetgo.EntryInfo{Kind: picsetgo.EntryImage, Width: d.h.width, Height: d.h.height, Name: "Composite"}}}
	if w, ok := d.meta["thumbnailWidth"].(int); ok {
		entries = append(entries, picsetgo.CollectionEntry{Info: picsetgo.EntryInfo{Kind: picsetgo.EntryPreview, Width: w, Height: d.meta["thumbnailHeight"].(int)}, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
			r, err := openCursor(context.Background(), bytes.NewReader(data))
			if err != nil {
				return nil, err
			}
			r.limits = l
			doc, err := readDocument(r, forThumbnail)
			if err != nil {
				return nil, err
			}
			if doc.thumbnail == nil {
				return nil, ErrNoThumbnail
			}
			return &picsetgo.Image{Format: "psd", Image: doc.thumbnail}, nil
		}})
	}
	return entries, nil
}
