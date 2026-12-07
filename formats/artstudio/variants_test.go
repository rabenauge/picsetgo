package artstudio

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestArtStudioLayoutsCellEdgesAndPNG(t *testing.T) {
	payload := make([]byte, 9000)
	// Fixed offsets exercise the last bit in a byte, next cell, next cell
	// row, and final bitmap byte. No decoder address helpers are used.
	for offset, value := range map[int]byte{
		0: 0x80, 7: 0x01, 8: 0x40, 312: 0x01, 320: 0x80, 7999: 0x01,
		8000: 0x16, 8001: 0x23, 8039: 0x45, 8040: 0x78, 8999: 0x9a,
	} {
		payload[offset] = value
	}
	foreground := map[image.Point]color.NRGBA{
		{0, 0}: {255, 255, 255, 255}, {7, 7}: {255, 255, 255, 255},
		{9, 0}: {136, 0, 0, 255}, {319, 0}: {204, 68, 204, 255},
		{0, 8}: {238, 238, 119, 255}, {319, 199}: {102, 68, 0, 255},
	}
	backgrounds := []struct {
		rect  image.Rectangle
		color color.NRGBA
	}{
		{image.Rect(0, 0, 8, 8), color.NRGBA{0, 0, 170, 255}},
		{image.Rect(8, 0, 16, 8), color.NRGBA{170, 255, 238, 255}},
		{image.Rect(312, 0, 320, 8), color.NRGBA{0, 204, 85, 255}},
		{image.Rect(0, 8, 8, 16), color.NRGBA{221, 136, 85, 255}},
		{image.Rect(312, 192, 320, 200), color.NRGBA{255, 119, 119, 255}},
	}
	for _, tc := range []struct {
		name           string
		prg, hasBorder bool
	}{
		{"raw without border", false, false},
		{"raw with border", false, true},
		{"PRG without border", true, false},
		{"PRG with border", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var data []byte
			if tc.prg {
				data = []byte{0x34, 0x12}
			}
			data = append(data, payload...)
			border := -1
			if tc.hasBorder {
				data = append(data, 0xfe) // only the low nibble is a color index
				border = 14
			}
			original := bytes.Clone(data)
			decoded, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Format != "artstudio" || decoded.Meta["hasBorder"] != tc.hasBorder || decoded.Meta["borderColor"] != border {
				t.Fatalf("format=%q metadata=%v", decoded.Format, decoded.Meta)
			}
			address, present := decoded.Meta["loadAddress"]
			if present != tc.prg || (present && address != "$1234") {
				t.Fatalf("loadAddress=%v present=%v", address, present)
			}
			encoded, err := picsetgo.EncodePNG(decoded)
			if err != nil {
				t.Fatal(err)
			}
			exported, err := png.Decode(bytes.NewReader(encoded))
			if err != nil {
				t.Fatal(err)
			}
			for _, img := range []image.Image{decoded.Image, exported} {
				if img.Bounds() != image.Rect(0, 0, 320, 200) {
					t.Fatalf("bounds=%v", img.Bounds())
				}
				for y := 0; y < 200; y++ {
					for x := 0; x < 320; x++ {
						point := image.Pt(x, y)
						want, isForeground := foreground[point]
						if !isForeground {
							want = color.NRGBA{A: 255}
							for _, cell := range backgrounds {
								if point.In(cell.rect) {
									want = cell.color
									break
								}
							}
						}
						if got := color.NRGBAModel.Convert(img.At(x, y)); got != want {
							t.Fatalf("pixel(%d,%d)=%v, want %v", x, y, got, want)
						}
					}
				}
			}
			if !bytes.Equal(data, original) {
				t.Fatal("input changed")
			}
		})
	}
}

func TestArtStudioRejectsIncompleteAndOverlongFiles(t *testing.T) {
	// 9000 through 9003 are all valid layouts; shorter/longer files are not.
	for _, size := range []int{0, 2, 8000, 8999, 9004, 18000} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			data := make([]byte, size)
			if (Decoder{}).Match(data) {
				t.Fatal("Match accepted invalid length")
			}
			if img, err := (Decoder{}).Decode(data); err == nil || img != nil {
				t.Fatalf("Decode=(%v,%v), want nil image and error", img, err)
			}
		})
	}
}
