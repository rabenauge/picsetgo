// Package gemimg implements a decoder for GEM .IMG images.
package gemimg

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/bitplane"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "gemimg" }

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
		Format:      "gemimg",
		Description: "GEM .IMG image format (Atari ST/PC 16-color bitmap)",
		Extensions:  []string{".img"},
		MimeTypes:   []string{"image/x-gem-img"},
	}
}

func (Decoder) Match(data []byte) bool {
	if len(data) < 52 {
		return false
	}
	width := int(binary.BigEndian.Uint16(data[0:2]))
	height := int(binary.BigEndian.Uint16(data[2:4]))
	if width <= 0 || height <= 0 || width > 2048 || height > 2048 {
		return false
	}
	planeRowBytes := ((width + 15) / 16) * 2
	expected := 4 + 48 + height*4*planeRowBytes
	return len(data) == expected
}

func (Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	d := Decoder{}
	if !d.Match(data) {
		return nil, errors.New("not a GEM IMG image")
	}
	width := int(binary.BigEndian.Uint16(data[0:2]))
	height := int(binary.BigEndian.Uint16(data[2:4]))

	palette := make(color.Palette, 16)
	for i := 0; i < 16; i++ {
		r := normalizeChannel(data[4+i*3])
		g := normalizeChannel(data[4+i*3+1])
		b := normalizeChannel(data[4+i*3+2])
		palette[i] = color.RGBA{R: r, G: g, B: b, A: 255}
	}

	img := image.NewPaletted(image.Rect(0, 0, width, height), palette)
	planeRowBytes := ((width + 15) / 16) * 2
	rowBytes := 4 * planeRowBytes
	raster := data[52:]
	for y := range height {
		row := img.Pix[y*img.Stride:][:width]
		bitplane.DecodeRow(row, raster[:rowBytes], planeRowBytes, 4)
		raster = raster[rowBytes:]
	}

	return &picsetgo.Image{
		Image:  img,
		Format: "gemimg",
		Meta: map[string]any{
			"width":   width,
			"height":  height,
			"palette": 16,
			"depth":   4,
		},
	}, nil
}

func normalizeChannel(v byte) byte {
	if v <= 63 {
		return byte((int(v)*255 + 31) / 63)
	}
	return v
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	if !(Decoder{}).Match(data) {
		return image.Config{}, image.ErrFormat
	}
	return image.Config{Width: int(binary.BigEndian.Uint16(data)), Height: int(binary.BigEndian.Uint16(data[2:]))}, nil
}
