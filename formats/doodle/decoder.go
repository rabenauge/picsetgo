// Package doodle registers the C64 Doodle bitmap layout (load address $5c00).
package doodle

import (
	"errors"
	"image"
	"image/color"
	"slices"

	"github.com/rabenauge/picsetgo"
)

type Decoder struct{}

func init()                    { picsetgo.Register(Decoder{}) }
func (Decoder) Format() string { return "doodle" }
func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: "doodle", Description: "C64 Doodle HiRes bitmap", Extensions: []string{".dd"}, MimeTypes: []string{"application/x-c64-image"}}
}
func (Decoder) Match(data []byte) bool { return len(data) == 9218 && data[0] == 0 && data[1] == 0x5c }
func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not a C64 Doodle image")
	}
	img := image.NewPaletted(image.Rect(0, 0, 320, 200), doodlePalette())
	for cy := 0; cy < 25; cy++ {
		for cx := 0; cx < 40; cx++ {
			cell := cy*40 + cx
			screen := data[2+cell]
			for y := 0; y < 8; y++ {
				bits := data[1026+cell*8+y]
				for x := 0; x < 8; x++ {
					code := screen & 15
					if bits&(0x80>>x) != 0 {
						code = screen >> 4
					}
					img.Pix[(cy*8+y)*320+cx*8+x] = code
				}
			}
		}
	}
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
