// Package pcx registers a decoder for ZSoft PC Paintbrush PCX files.
package pcx

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const headerSize = 128

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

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

func (Decoder) Match(data []byte) bool {
	return len(data) >= headerSize &&
		data[0] == 0x0a &&
		data[2] == 0x01 &&
		data[65] > 0
}

type header struct {
	Version      uint8
	BitsPerPixel uint8
	XMin         uint16
	YMin         uint16
	XMax         uint16
	YMax         uint16
	Palette16    [16]color.RGBA
	Planes       uint8
	BytesPerLine uint16
	PaletteInfo  uint16
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not a PCX image")
	}
	h := parseHeader(data[:headerSize])
	if h.XMax < h.XMin || h.YMax < h.YMin {
		return nil, errors.New("invalid PCX dimensions")
	}
	width := int(h.XMax-h.XMin) + 1
	height := int(h.YMax-h.YMin) + 1
	if err := imagelimit.Dimensions(width, height); err != nil {
		return nil, err
	}
	if h.BytesPerLine == 0 {
		return nil, errors.New("invalid PCX bytes per line")
	}
	rowBits, err := imagelimit.Mul(width, int(h.BitsPerPixel))
	if err != nil {
		return nil, fmt.Errorf("invalid PCX row size: %w", err)
	}
	roundedRowBits, err := imagelimit.Sum(rowBits, 7)
	if err != nil {
		return nil, fmt.Errorf("invalid PCX row size: %w", err)
	}
	minBytesPerLine := roundedRowBits / 8
	if int(h.BytesPerLine) < minBytesPerLine {
		return nil, fmt.Errorf("invalid PCX bytes per line %d, need at least %d", h.BytesPerLine, minBytesPerLine)
	}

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
	mode := ""
	switch {
	case h.BitsPerPixel == 8 && h.Planes == 1:
		mode = "indexed-8"
		img, err = raster.decodeIndexed8(palette256(h, data, hasPalette), width, height, rowBytes)
	case h.BitsPerPixel == 8 && h.Planes == 3:
		mode = "rgb-24"
		img, err = raster.decodeRGB24(width, height, rowBytes)
	case h.BitsPerPixel == 1 && h.Planes == 1:
		mode = "monochrome-1"
		img, err = raster.decodePackedIndexed(monoPalette(h), width, height, rowBytes, 1)
	case h.BitsPerPixel == 1 && h.Planes >= 2 && h.Planes <= 4:
		mode = fmt.Sprintf("indexed-%d-planar", 1<<h.Planes)
		img, err = raster.decodePlanarIndexed(palette16(h), width, height, rowBytes, planes)
	case h.Planes == 1 && (h.BitsPerPixel == 2 || h.BitsPerPixel == 4):
		mode = fmt.Sprintf("indexed-%d-packed", 1<<h.BitsPerPixel)
		img, err = raster.decodePackedIndexed(palette16(h), width, height, rowBytes, int(h.BitsPerPixel))
	default:
		if err := raster.expand(nil, expected); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("unsupported PCX layout: %d bits per pixel across %d planes", h.BitsPerPixel, h.Planes)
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
			"version":      int(h.Version),
			"bitsPerPixel": int(h.BitsPerPixel),
			"planes":       int(h.Planes),
			"bytesPerLine": int(h.BytesPerLine),
			"paletteInfo":  int(h.PaletteInfo),
			"mode":         mode,
		},
	}, nil
}

func parseHeader(data []byte) header {
	var h header
	h.Version = data[1]
	h.BitsPerPixel = data[3]
	h.XMin = binary.LittleEndian.Uint16(data[4:6])
	h.YMin = binary.LittleEndian.Uint16(data[6:8])
	h.XMax = binary.LittleEndian.Uint16(data[8:10])
	h.YMax = binary.LittleEndian.Uint16(data[10:12])
	for i := 0; i < 16; i++ {
		o := 16 + i*3
		h.Palette16[i] = color.RGBA{R: data[o], G: data[o+1], B: data[o+2], A: 255}
	}
	h.Planes = data[65]
	h.BytesPerLine = binary.LittleEndian.Uint16(data[66:68])
	h.PaletteInfo = binary.LittleEndian.Uint16(data[68:70])
	return h
}

func hasVGAPalette(data []byte) bool {
	return len(data) >= headerSize+769 && data[len(data)-769] == 0x0c
}

func monoPalette(h header) color.Palette {
	c0 := h.Palette16[0]
	c1 := h.Palette16[1]
	if c0.R == 0 && c0.G == 0 && c0.B == 0 && c1.R == 0 && c1.G == 0 && c1.B == 0 {
		return color.Palette{color.Black, color.White}
	}
	return color.Palette{c0, c1}
}

func palette256(h header, data []byte, hasVGAPalette bool) color.Palette {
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

func palette16(h header) color.Palette {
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

func palette16Empty(h header) bool {
	for _, c := range h.Palette16 {
		if c.R != 0 || c.G != 0 || c.B != 0 {
			return false
		}
	}
	return true
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	if !(Decoder{}).Match(data) {
		return image.Config{}, image.ErrFormat
	}
	h := parseHeader(data)
	return image.Config{Width: int(h.XMax) - int(h.XMin) + 1, Height: int(h.YMax) - int(h.YMin) + 1}, nil
}

func (d Decoder) MatchHeader(data []byte) bool { return d.Match(data) }
