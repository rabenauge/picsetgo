package openraster

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"golang.org/x/image/draw"
)

// Encoder writes an OpenRaster document with PNG-backed raster layers.
type Encoder struct{}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	return picsetgo.ExportFormatInfo{
		FormatInfo: (Decoder{}).FormatInfo(), SupportsTransparency: true,
		SupportsPartialAlpha: true, MaxBitDepth: 16,
	}
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	if options != nil {
		return fmt.Errorf("%w: OpenRaster does not use format options", picsetgo.ErrInvalidEncodeOptions)
	}
	if w == nil || img == nil || img.Image == nil {
		return errors.New("OpenRaster export requires a writer and image")
	}
	size := img.Bounds().Size()
	if err := imagelimit.Dimensions(size.X, size.Y); err != nil {
		return err
	}
	doc, _ := img.Hardware.(*Document)
	if doc == nil {
		if img.Format == format {
			return errors.New("cannot preserve this OpenRaster document's editable layers")
		}
		doc = &Document{Layers: []Layer{{Name: "Layer 1", Image: img.Image, Opacity: 1}}}
	}
	var assets []image.Image
	nodes, err := encodeLayers(doc.Layers, &assets, 0)
	if err != nil {
		return err
	}
	manifest := documentXML{
		Version: specVersion, Name: doc.Name, Width: size.X, Height: size.Y,
		XRes: doc.XRes, YRes: doc.YRes, Roots: []nodeXML{{Nodes: nodes}},
	}
	if manifest.XRes <= 0 || manifest.YRes <= 0 {
		manifest.XRes, manifest.YRes = 0, 0
	}
	stack, err := xml.Marshal(manifest)
	if err != nil {
		return err
	}
	if len(stack)+len(xml.Header) > maxStackBytes {
		return errors.New("OpenRaster stack.xml exceeds size limit")
	}
	z := zip.NewWriter(w)
	if err := writeArchive(z, img.Image, stack, assets); err != nil {
		return err
	}
	return z.Close()
}

func encodeLayers(layers []Layer, assets *[]image.Image, depth int) ([]nodeXML, error) {
	if depth >= maxStackDepth {
		return nil, errors.New("OpenRaster layer groups are nested too deeply")
	}
	nodes := make([]nodeXML, 0, len(layers))
	for _, layer := range layers {
		if !validOpacity(layer.Opacity) {
			return nil, fmt.Errorf("invalid OpenRaster opacity %g", layer.Opacity)
		}
		opacity := layer.Opacity
		node := nodeXML{
			Name: layer.Name, Opacity: &opacity, CompositeOp: layer.CompositeOp, Selected: layer.Selected,
			EditLocked: layer.EditLocked, AlphaPreserve: layer.AlphaPreserve,
		}
		if layer.Hidden {
			node.Visibility = "hidden"
		}
		if layer.Image == nil {
			node.XMLName.Local = "stack"
			if !validIsolation(layer.Isolation) {
				return nil, fmt.Errorf("invalid OpenRaster isolation %q", layer.Isolation)
			}
			node.Isolation = layer.Isolation
			children, err := encodeLayers(layer.Layers, assets, depth+1)
			if err != nil {
				return nil, err
			}
			node.Nodes = children
		} else {
			node.XMLName.Local = "layer"
			x, y := layer.Offset.X, layer.Offset.Y
			if x < -maxLayerOffset-1 || x > maxLayerOffset || y < -maxLayerOffset-1 || y > maxLayerOffset {
				return nil, errors.New("OpenRaster layer offset exceeds the 32-bit range")
			}
			node.X, node.Y = int32(x), int32(y)
			size := layer.Image.Bounds().Size()
			if err := imagelimit.Dimensions(size.X, size.Y); err != nil {
				return nil, fmt.Errorf("OpenRaster layer %q: %w", layer.Name, err)
			}
			node.Source = assetPath(len(*assets))
			*assets = append(*assets, layer.Image)
		}
		nodes = append(nodes, node)
	}
	return nodes, nil
}

func assetPath(index int) string { return fmt.Sprintf("data/layer%d.png", index) }

func writeArchive(z *zip.Writer, merged image.Image, stack []byte, assets []image.Image) error {
	mime := []byte(mimeType)
	w, err := z.CreateRaw(&zip.FileHeader{
		Name: mimeName, Method: zip.Store, CRC32: crc32.ChecksumIEEE(mime),
		CompressedSize64: uint64(len(mime)), UncompressedSize64: uint64(len(mime)),
	})
	if err != nil {
		return err
	}
	if _, err := w.Write(mime); err != nil {
		return err
	}
	w, err = z.Create(stackName)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	if _, err := w.Write(stack); err != nil {
		return err
	}
	for index, pixels := range assets {
		if err := writePNG(z, assetPath(index), pixels); err != nil {
			return err
		}
	}
	if err := writePNG(z, mergedName, merged); err != nil {
		return err
	}
	return writePNG(z, thumbnailName, thumbnail(merged))
}

func writePNG(z *zip.Writer, name string, pixels image.Image) error {
	w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
	if err != nil {
		return err
	}
	// The saved composite must have 8- or 16-bit samples. Indexed Go images
	// otherwise produce PNGs with a bit depth as small as one.
	if palette, ok := pixels.ColorModel().(color.Palette); ok {
		pixels = nonIndexed{pixels, palettePNGModel(palette)}
	}
	if err := png.Encode(w, pixels); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

type nonIndexed struct {
	image.Image
	model color.Model
}

func (p nonIndexed) ColorModel() color.Model { return p.model }

func palettePNGModel(palette color.Palette) color.Model {
	for _, entry := range palette {
		switch entry.(type) {
		case color.NRGBA, *color.NRGBA, color.RGBA, *color.RGBA, color.Gray, *color.Gray, color.Alpha, *color.Alpha:
		default:
			// TIFF color maps and custom color models can have 16-bit samples.
			return color.NRGBA64Model
		}
	}
	return color.NRGBAModel
}

func (p nonIndexed) At(x, y int) color.Color {
	c := p.Image.At(x, y)
	// Expand straight 8-bit channels directly in a mixed-depth palette.
	// Converting through Color.RGBA would premultiply and lose low-alpha RGB.
	var n color.NRGBA
	switch v := c.(type) {
	case color.NRGBA:
		n = v
	case *color.NRGBA:
		n = *v
	case *color.NRGBA64:
		return *v
	default:
		return c
	}
	if p.model == color.NRGBAModel {
		return n
	}
	return color.NRGBA64{R: uint16(n.R) * 257, G: uint16(n.G) * 257, B: uint16(n.B) * 257, A: uint16(n.A) * 257}
}

func thumbnail(src image.Image) image.Image {
	size := src.Bounds().Size()
	width, height := size.X, size.Y
	const maximum = 256
	longSide := max(width, height)
	if longSide > maximum {
		width = max(1, int((int64(width)*maximum+int64(longSide)/2)/int64(longSide)))
		height = max(1, int((int64(height)*maximum+int64(longSide)/2)/int64(longSide)))
	}
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return dst
}
