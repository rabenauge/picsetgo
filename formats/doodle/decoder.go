// Package doodle registers a decoder and an encoder for C64 Doodle HiRes
// bitmaps with load address $5c00. [Encoder] requires a 320×200 image that
// already meets the format's per-cell color limits.
package doodle

import (
	"errors"
	"image"
	"image/color"
	"slices"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/c64hires"
)

type Decoder struct{}

func init()                    { picsetgo.Register(Decoder{}) }
func (Decoder) Format() string { return "doodle" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(false),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: "doodle", Description: "C64 Doodle HiRes bitmap", Extensions: []string{".dd"}, MimeTypes: []string{"application/x-c64-image"}}
}
func (Decoder) Match(data []byte) bool { return len(data) == 9218 && data[0] == 0 && data[1] == 0x5c }
func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not a C64 Doodle image")
	}
	img := image.NewPaletted(image.Rect(0, 0, 320, 200), doodlePalette())
	c64hires.Decode(img.Pix, data[1026:9026], data[2:1002])
	return &picsetgo.Image{Image: img, Format: d.Format(), Meta: map[string]any{"width": 320, "height": 200, "mode": "c64-hires-bitmap", "loadAddress": "$5c00", "hasBorder": false, "borderColor": -1, "c64NativeColorCodes": true, "padding": slices.Clone(data[1002:1026]), "trailer": slices.Clone(data[9026:])}}, nil
}

func doodlePalette() color.Palette {
	colors := defaultPalette()
	pal := make(color.Palette, len(colors))
	for i, c := range colors {
		pal[i] = c
	}
	return pal
}

// defaultPalette returns an independent canonical PAL-oriented display palette;
// native VIC-II color codes are positions, not nearest-color guesses.
func defaultPalette() []color.NRGBA {
	return []color.NRGBA{
		{R: 0, G: 0, B: 0, A: 255}, {R: 255, G: 255, B: 255, A: 255}, {R: 129, G: 51, B: 56, A: 255}, {R: 117, G: 206, B: 200, A: 255},
		{R: 142, G: 60, B: 151, A: 255}, {R: 86, G: 172, B: 77, A: 255}, {R: 46, G: 44, B: 155, A: 255}, {R: 237, G: 241, B: 113, A: 255},
		{R: 142, G: 80, B: 41, A: 255}, {R: 85, G: 56, B: 0, A: 255}, {R: 196, G: 108, B: 113, A: 255}, {R: 74, G: 74, B: 74, A: 255},
		{R: 123, G: 123, B: 123, A: 255}, {R: 169, G: 255, B: 159, A: 255}, {R: 112, G: 109, B: 235, A: 255}, {R: 178, G: 178, B: 178, A: 255},
	}
}

func (d Decoder) ImageConfig(data []byte) (image.Config, error) {
	if !d.Match(data) {
		return image.Config{}, image.ErrFormat
	}
	return image.Config{Width: 320, Height: 200}, nil
}
