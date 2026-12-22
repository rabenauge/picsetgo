// Package zxspectrum registers a decoder for ZX Spectrum .SCR screen dumps.
package zxspectrum

import (
	"errors"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/bitplane"
)

const (
	width         = 256
	height        = 192
	bitmapSize    = 6144
	attributeSize = 768
	screenSize    = bitmapSize + attributeSize
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "zxspectrum-scr" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(false),
		SupportsAnimation: new(true), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "zxspectrum-scr",
		Description: "ZX Spectrum .SCR screen dump",
		Extensions:  []string{".scr"},
	}
}

func (Decoder) Match(data []byte) bool {
	return len(data) == screenSize
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not a ZX Spectrum .SCR image")
	}

	img := render(data, false)
	hasFlash := containsFlash(data[bitmapSize:])

	out := &picsetgo.Image{
		Image:  img,
		Format: d.Format(),
		Meta: map[string]any{
			"width":       width,
			"height":      height,
			"mode":        "zx-spectrum-screen",
			"hasFlash":    hasFlash,
			"paletteBits": 4,
		},
	}
	if hasFlash {
		out.Frames = []picsetgo.AnimationFrame{
			{Image: img, Delay: 32},
			{Image: render(data, true), Delay: 32},
		}
	}

	return out, nil
}

func render(data []byte, flashPhase bool) *image.Paletted {
	pal := spectrumPalette()
	img := image.NewPaletted(image.Rect(0, 0, width, height), pal)

	for y := range height {
		renderIndexRow(img.Pix[y*img.Stride:][:width], data[:bitmapSize], data[bitmapSize:], y, flashPhase)
	}
	return img
}

func renderIndexRow(dst, bitmap, attributes []byte, y int, flashPhase bool) {
	row := bitmap[bitmapOffset(y, 0):][:width/8]
	attrs := attributes[attributeOffset(y, 0):][:width/8]
	for x, bits := range row {
		attr := attrs[x]
		bright := (attr >> 3) & 8
		ink := (attr & 7) | bright
		paper := (attr >> 3) & 15
		if flashPhase && attr&0x80 != 0 {
			ink, paper = paper, ink
		}
		bitplane.PutMonoByte(dst, bits, paper, ink)
		dst = dst[8:]
	}
}

func bitmapOffset(y, xByte int) int {
	return ((y & 0xc0) << 5) | ((y & 0x07) << 8) | ((y & 0x38) << 2) | xByte
}

func attributeOffset(y, xByte int) int {
	return (y/8)*(width/8) + xByte
}

func containsFlash(attrs []byte) bool {
	for _, attr := range attrs {
		if attr&0x80 != 0 {
			return true
		}
	}
	return false
}

func spectrumPalette() color.Palette {
	return color.Palette{
		color.RGBA{0x00, 0x00, 0x00, 0xff}, // 0 black
		color.RGBA{0x00, 0x00, 0xd7, 0xff}, // 1 blue
		color.RGBA{0xd7, 0x00, 0x00, 0xff}, // 2 red
		color.RGBA{0xd7, 0x00, 0xd7, 0xff}, // 3 magenta
		color.RGBA{0x00, 0xd7, 0x00, 0xff}, // 4 green
		color.RGBA{0x00, 0xd7, 0xd7, 0xff}, // 5 cyan
		color.RGBA{0xd7, 0xd7, 0x00, 0xff}, // 6 yellow
		color.RGBA{0xd7, 0xd7, 0xd7, 0xff}, // 7 white
		color.RGBA{0x00, 0x00, 0x00, 0xff}, // 8 bright black
		color.RGBA{0x00, 0x00, 0xff, 0xff}, // 9 bright blue
		color.RGBA{0xff, 0x00, 0x00, 0xff}, // 10 bright red
		color.RGBA{0xff, 0x00, 0xff, 0xff}, // 11 bright magenta
		color.RGBA{0x00, 0xff, 0x00, 0xff}, // 12 bright green
		color.RGBA{0x00, 0xff, 0xff, 0xff}, // 13 bright cyan
		color.RGBA{0xff, 0xff, 0x00, 0xff}, // 14 bright yellow
		color.RGBA{0xff, 0xff, 0xff, 0xff}, // 15 bright white
	}
}

func (d Decoder) ImageConfig(data []byte) (image.Config, error) {
	if !d.Match(data) {
		return image.Config{}, image.ErrFormat
	}
	return image.Config{Width: width, Height: height}, nil
}
