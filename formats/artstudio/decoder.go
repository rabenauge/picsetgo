// Package artstudio registers a decoder and an encoder for C64 standard
// HiRes bitmaps. [Encoder] writes the Art Studio layout and checks the
// 320×200 image against the two-color limit in each 8×8 cell.
package artstudio

import (
	"errors"
	"fmt"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/c64hires"
)

const (
	bitmapSize      = 8000
	screenSize      = 1000
	payloadSize     = bitmapSize + screenSize + 1
	payloadNoBorder = bitmapSize + screenSize
	nativeFileSize  = 2 + payloadNoBorder + 7
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "artstudio" }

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
		Format:      "artstudio",
		Description: "C64 standard HiRes bitmap / Art Studio layout",
		Extensions:  []string{".art", ".hires", ".prg"},
	}
}

// Match accepts raw C64 HiRes frame data and PRG-style files with a two-byte
// little-endian C64 load address. Some collections omit the border color byte.
func (Decoder) Match(data []byte) bool {
	if len(data) == nativeFileSize {
		return data[0] == 0x00 && data[1] == 0x20
	}
	switch len(data) {
	case payloadSize, payloadSize + 2, payloadNoBorder, payloadNoBorder + 2:
		return true
	default:
		return false
	}
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not a C64 Art Studio image")
	}

	loadAddress := -1
	off := 0
	payloadLen := len(data)
	if len(data) == payloadSize+2 || len(data) == payloadNoBorder+2 || len(data) == nativeFileSize {
		loadAddress = int(data[0]) | int(data[1])<<8
		off = 2
		payloadLen -= 2
	}

	bitmap := data[off : off+bitmapSize]
	screen := data[off+bitmapSize : off+bitmapSize+screenSize]
	border := -1
	if payloadLen == payloadSize {
		border = int(data[off+payloadSize-1] & 0x0f)
	}

	img := image.NewPaletted(image.Rect(0, 0, 320, 200), c64Palette())
	c64hires.Decode(img.Pix, bitmap, screen)

	meta := map[string]any{
		"width":       320,
		"height":      200,
		"mode":        "c64-hires-bitmap",
		"hasBorder":   border >= 0,
		"borderColor": border,
	}
	if loadAddress >= 0 {
		meta["loadAddress"] = fmt.Sprintf("$%04x", loadAddress)
	}
	if len(data) == nativeFileSize {
		meta["trailer"] = append([]byte(nil), data[off+payloadNoBorder:]...)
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

func (d Decoder) ImageConfig(data []byte) (image.Config, error) {
	if !d.Match(data) {
		return image.Config{}, image.ErrFormat
	}
	return image.Config{Width: 320, Height: 200}, nil
}
