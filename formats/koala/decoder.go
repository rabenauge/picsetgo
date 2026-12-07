// Package koala registers a decoder for C64 KoalaPainter / Advanced Art Studio
// multicolor bitmap files.
package koala

import (
	"errors"
	"fmt"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo"
)

const (
	bitmapSize  = 8000
	screenSize  = 1000
	colorSize   = 1000
	payloadSize = bitmapSize + screenSize + colorSize + 1
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "koala" }

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "koala",
		Description: "C64 KoalaPainter multicolor bitmap image",
		Extensions:  []string{".koa", ".kla", ".prg"},
	}
}

// Match accepts the common .koa/.kla form with a two-byte little-endian C64
// load address, and also raw 10001-byte payloads without a load address.
func (Decoder) Match(data []byte) bool {
	if len(data) == payloadSize {
		return true
	}
	if len(data) == payloadSize+2 {
		// Most Koala files load at $6000. Some tools emit $6001 or other nearby
		// addresses, so length is the main discriminator and the address is kept as metadata.
		return true
	}
	return false
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not a KoalaPainter image")
	}

	loadAddress := -1
	off := 0
	if len(data) == payloadSize+2 {
		loadAddress = int(data[0]) | int(data[1])<<8
		off = 2
	}

	bitmap := data[off : off+bitmapSize]
	screen := data[off+bitmapSize : off+bitmapSize+screenSize]
	colorRAM := data[off+bitmapSize+screenSize : off+bitmapSize+screenSize+colorSize]
	background := data[off+payloadSize-1] & 0x0f

	img := image.NewPaletted(image.Rect(0, 0, 320, 200), c64Palette())
	for y := 0; y < 200; y++ {
		row := img.Pix[y*img.Stride : y*img.Stride+320]
		cellY := y / 8
		rowInCell := y % 8
		for cellX := 0; cellX < 40; cellX++ {
			cell := cellY*40 + cellX
			b := bitmap[cell*8+rowInCell]

			// In C64 multicolor bitmap mode every two bits describe one double-wide pixel.
			colors := [4]uint8{
				background,
				screen[cell] >> 4,
				screen[cell] & 0x0f,
				colorRAM[cell] & 0x0f,
			}

			for pair := 0; pair < 4; pair++ {
				shift := uint(6 - pair*2)
				idx := (b >> shift) & 0x03
				col := colors[idx]
				x := cellX*8 + pair*2
				row[x], row[x+1] = col, col
			}
		}
	}

	meta := map[string]any{
		"width":      320,
		"height":     200,
		"mode":       "c64-multicolor-bitmap",
		"background": int(background),
	}
	if loadAddress >= 0 {
		meta["loadAddress"] = fmt.Sprintf("$%04x", loadAddress)
	}

	return &picsetgo.Image{Image: img, Format: d.Format(), Meta: meta}, nil
}

func c64Palette() color.Palette {
	return color.Palette{
		color.RGBA{0x00, 0x00, 0x00, 0xff}, // 0 black
		color.RGBA{0xff, 0xff, 0xff, 0xff}, // 1 white
		color.RGBA{0x88, 0x00, 0x00, 0xff}, // 2 red
		color.RGBA{0xaa, 0xff, 0xee, 0xff}, // 3 cyan
		color.RGBA{0xcc, 0x44, 0xcc, 0xff}, // 4 purple
		color.RGBA{0x00, 0xcc, 0x55, 0xff}, // 5 green
		color.RGBA{0x00, 0x00, 0xaa, 0xff}, // 6 blue
		color.RGBA{0xee, 0xee, 0x77, 0xff}, // 7 yellow
		color.RGBA{0xdd, 0x88, 0x55, 0xff}, // 8 orange
		color.RGBA{0x66, 0x44, 0x00, 0xff}, // 9 brown
		color.RGBA{0xff, 0x77, 0x77, 0xff}, // 10 light red
		color.RGBA{0x33, 0x33, 0x33, 0xff}, // 11 dark gray
		color.RGBA{0x77, 0x77, 0x77, 0xff}, // 12 gray
		color.RGBA{0xaa, 0xff, 0x66, 0xff}, // 13 light green
		color.RGBA{0x00, 0x88, 0xff, 0xff}, // 14 light blue
		color.RGBA{0xbb, 0xbb, 0xbb, 0xff}, // 15 light gray
	}
}
