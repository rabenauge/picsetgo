// Package zxspectrum registers a decoder for ZX Spectrum .SCR screen dumps.
package zxspectrum

import (
	"errors"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo"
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

	for y := 0; y < height; y++ {
		for xByte := 0; xByte < width/8; xByte++ {
			b := data[bitmapOffset(y, xByte)]
			attr := data[bitmapSize+attributeOffset(y, xByte)]

			ink := attr & 0x07
			paper := (attr >> 3) & 0x07
			if attr&0x40 != 0 {
				ink += 8
				paper += 8
			}
			if flashPhase && attr&0x80 != 0 {
				ink, paper = paper, ink
			}

			for bit := 0; bit < 8; bit++ {
				idx := paper
				if b&(1<<uint(7-bit)) != 0 {
					idx = ink
				}
				img.SetColorIndex(xByte*8+bit, y, idx)
			}
		}
	}

	return img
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
