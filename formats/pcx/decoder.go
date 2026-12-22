// Package pcx registers a decoder for ZSoft PC Paintbrush PCX files.
package pcx

import (
	"fmt"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/pcxfile"
)

const headerSize = pcxfile.HeaderSize

type Decoder struct{}

func (Decoder) Format() string { return "pcx" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(false),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "pcx",
		Description: "ZSoft PC Paintbrush PCX image",
		Extensions:  []string{".pcx"},
	}
}

func (Decoder) Match(data []byte) bool { return pcxfile.Match(data) }

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	h, err := pcxfile.Parse(data)
	if err != nil {
		return nil, err
	}
	width, height := h.Width(), h.Height()
	rowBytes := int(h.BytesPerLine)
	planes := int(h.Planes)
	expected, err := imagelimit.Bytes(height, planes, rowBytes)
	if err != nil {
		return nil, fmt.Errorf("invalid PCX raster size: %w", err)
	}
	// Only 8-bit indexed images can carry a trailing 256-color VGA palette.
	hasPalette := h.BitsPerPixel == 8 && h.Planes == 1 && hasVGAPalette(data)
	rasterEnd := len(data)
	if hasPalette {
		rasterEnd -= 769
	}
	encoded := data[headerSize:rasterEnd]
	raster := rleRaster{encoded: encoded, expected: expected}
	// A two-byte command can expand to at most 63 bytes. Check impossible
	// sizes without allocating pixels, and still report the actual RLE error.
	if len(encoded) < 2*(expected/63)+min(expected%63, 2) {
		return nil, raster.expand(nil, expected)
	}

	var img image.Image
	mode, pal := layout(h, data, hasPalette)
	switch {
	case mode == "":
		if err := raster.expand(nil, expected); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("unsupported PCX layout: %d bits per pixel across %d planes", h.BitsPerPixel, h.Planes)
	case h.BitsPerPixel == 8 && planes == 1:
		img, err = raster.decodeIndexed8(pal, width, height, rowBytes)
	case h.BitsPerPixel == 8:
		img, err = raster.decodeRGB24(width, height, rowBytes)
	case planes > 1:
		img, err = raster.decodePlanarIndexed(pal, width, height, rowBytes, planes)
	default:
		img, err = raster.decodePackedIndexed(pal, width, height, rowBytes, int(h.BitsPerPixel))
	}
	if err != nil {
		return nil, err
	}

	var warnings []string
	if raster.run > 0 {
		warnings = append(warnings, fmt.Sprintf("PCX final RLE run exceeds the declared raster by %d bytes; discarded the excess", raster.run))
	}
	if raster.emptyRuns > 0 {
		warnings = append(warnings, fmt.Sprintf("PCX raster contains %d zero-length RLE packets; skipped them", raster.emptyRuns))
	}
	return &picsetgo.Image{Warnings: warnings,
		Image:  img,
		Format: d.Format(),
		Meta: map[string]any{
			"width":        width,
			"height":       height,
			"xResolution":  int(h.XResolution),
			"yResolution":  int(h.YResolution),
			"version":      int(h.Version),
			"bitsPerPixel": int(h.BitsPerPixel),
			"planes":       int(h.Planes),
			"bytesPerLine": int(h.BytesPerLine),
			"paletteInfo":  int(h.PaletteInfo),
			"mode":         mode,
		},
	}, nil
}

func layout(h pcxfile.Header, data []byte, vga bool) (string, color.Palette) {
	switch {
	case h.BitsPerPixel == 8 && h.Planes == 1:
		return "indexed-8", palette256(h, data, vga)
	case h.BitsPerPixel == 8 && h.Planes == 3:
		return "rgb-24", nil
	case h.BitsPerPixel == 1 && h.Planes == 1:
		return "monochrome-1", monoPalette(h)
	case h.BitsPerPixel == 1 && h.Planes >= 2 && h.Planes <= 4:
		return fmt.Sprintf("indexed-%d-planar", 1<<h.Planes), palette16(h)
	case h.Planes == 1 && (h.BitsPerPixel == 2 || h.BitsPerPixel == 4):
		return fmt.Sprintf("indexed-%d-packed", 1<<h.BitsPerPixel), palette16(h)
	default:
		return "", nil
	}
}

func hasVGAPalette(data []byte) bool {
	return len(data) >= headerSize+769 && data[len(data)-769] == 0x0c
}

func monoPalette(h pcxfile.Header) color.Palette {
	c0 := h.Palette16[0]
	c1 := h.Palette16[1]
	if c0.R == 0 && c0.G == 0 && c0.B == 0 && c1.R == 0 && c1.G == 0 && c1.B == 0 {
		return color.Palette{color.Black, color.White}
	}
	return color.Palette{c0, c1}
}

func palette256(h pcxfile.Header, data []byte, hasVGAPalette bool) color.Palette {
	pal := make(color.Palette, 256)
	if hasVGAPalette {
		palStart := len(data) - 768
		for i := 0; i < 256; i++ {
			o := palStart + i*3
			pal[i] = color.RGBA{R: data[o], G: data[o+1], B: data[o+2], A: 255}
		}
		return pal
	}
	for i := 0; i < 16; i++ {
		pal[i] = h.Palette16[i]
	}
	for i := 16; i < 256; i++ {
		v := uint8(i)
		pal[i] = color.RGBA{R: v, G: v, B: v, A: 255}
	}
	return pal
}

func palette16(h pcxfile.Header) color.Palette {
	if !palette16Empty(h) {
		pal := make(color.Palette, 16)
		for i := range pal {
			pal[i] = h.Palette16[i]
		}
		return pal
	}
	return color.Palette{
		color.RGBA{0x00, 0x00, 0x00, 0xff},
		color.RGBA{0x00, 0x00, 0xaa, 0xff},
		color.RGBA{0x00, 0xaa, 0x00, 0xff},
		color.RGBA{0x00, 0xaa, 0xaa, 0xff},
		color.RGBA{0xaa, 0x00, 0x00, 0xff},
		color.RGBA{0xaa, 0x00, 0xaa, 0xff},
		color.RGBA{0xaa, 0x55, 0x00, 0xff},
		color.RGBA{0xaa, 0xaa, 0xaa, 0xff},
		color.RGBA{0x55, 0x55, 0x55, 0xff},
		color.RGBA{0x55, 0x55, 0xff, 0xff},
		color.RGBA{0x55, 0xff, 0x55, 0xff},
		color.RGBA{0x55, 0xff, 0xff, 0xff},
		color.RGBA{0xff, 0x55, 0x55, 0xff},
		color.RGBA{0xff, 0x55, 0xff, 0xff},
		color.RGBA{0xff, 0xff, 0x55, 0xff},
		color.RGBA{0xff, 0xff, 0xff, 0xff},
	}
}

func palette16Empty(h pcxfile.Header) bool {
	for _, c := range h.Palette16 {
		if c.R != 0 || c.G != 0 || c.B != 0 {
			return false
		}
	}
	return true
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	h, err := pcxfile.Parse(data)
	if err != nil {
		return image.Config{}, err
	}
	mode, pal := layout(h, data, hasVGAPalette(data))
	if mode == "" {
		return image.Config{}, fmt.Errorf("unsupported PCX layout: %d bits per pixel across %d planes", h.BitsPerPixel, h.Planes)
	}
	cfg := image.Config{ColorModel: color.RGBAModel, Width: h.Width(), Height: h.Height()}
	if pal != nil {
		cfg.ColorModel = pal
	}
	return cfg, nil
}

func (d Decoder) MatchHeader(data []byte) bool { return d.Match(data) }
