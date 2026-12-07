package koala

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestKoalaCellEdgesColorBitsAndLoadAddresses(t *testing.T) {
	payload := make([]byte, 10001)
	// Literal locations: first/last row in a cell, next cell, next cell row,
	// right edge and final screen byte. Each byte holds four pixel pairs.
	for offset, b := range map[int]byte{
		0: 0x1b, 7: 0xe4, 8: 0x55, 312: 0xaa, 320: 0xff, 7999: 0x1b,
		8000: 0x23, 8001: 0x17, 8039: 0x24, 8999: 0xbc,
		9000: 0xf5, 9040: 0xfa, 9999: 0xfd, 10000: 0xf6,
	} {
		payload[offset] = b
	}
	blue := color.NRGBA{0, 0, 170, 255}
	red := color.NRGBA{136, 0, 0, 255}
	cyan := color.NRGBA{170, 255, 238, 255}
	green := color.NRGBA{0, 204, 85, 255}
	white := color.NRGBA{255, 255, 255, 255}
	purple := color.NRGBA{204, 68, 204, 255}
	lightRed := color.NRGBA{255, 119, 119, 255}
	special := map[image.Point]color.NRGBA{}
	for _, row := range []struct {
		x, y  int
		pairs [4]color.NRGBA
	}{
		{0, 0, [4]color.NRGBA{blue, red, cyan, green}},
		{0, 7, [4]color.NRGBA{green, cyan, red, blue}},
		{8, 0, [4]color.NRGBA{white, white, white, white}},
		{312, 0, [4]color.NRGBA{purple, purple, purple, purple}},
		{0, 8, [4]color.NRGBA{lightRed, lightRed, lightRed, lightRed}},
		{312, 199, [4]color.NRGBA{blue, {51, 51, 51, 255}, {119, 119, 119, 255}, {170, 255, 102, 255}}},
	} {
		for pair, c := range row.pairs {
			special[image.Pt(row.x+2*pair, row.y)] = c
			special[image.Pt(row.x+2*pair+1, row.y)] = c
		}
	}
	for _, tc := range []struct {
		name    string
		prefix  []byte
		address string
	}{
		{"raw payload", nil, ""},
		{"standard load address", []byte{0x00, 0x60}, "$6000"},
		{"alternate load address", []byte{0x34, 0x12}, "$1234"},
		{"maximum load address", []byte{0xff, 0xff}, "$ffff"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := append(bytes.Clone(tc.prefix), payload...)
			original := bytes.Clone(data)
			decoded, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Format != "koala" || decoded.Meta["background"] != 6 {
				t.Fatalf("format=%q metadata=%v", decoded.Format, decoded.Meta)
			}
			address, hasAddress := decoded.Meta["loadAddress"]
			if hasAddress != (tc.address != "") || (hasAddress && address != tc.address) {
				t.Fatalf("loadAddress=%v present=%v, want %q", address, hasAddress, tc.address)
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
						want, ok := special[image.Pt(x, y)]
						if !ok {
							want = blue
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

func TestKoalaRejectsIncompleteAndOverlongFiles(t *testing.T) {
	for _, size := range []int{0, 2, 8000, 9000, 10000, 10002, 10004, 20002} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			data := make([]byte, size)
			if (Decoder{}).Match(data) {
				t.Fatal("Match accepted wrong size")
			}
			if img, err := (Decoder{}).Decode(data); err == nil || img != nil {
				t.Fatalf("Decode=(%v,%v), want nil image and error", img, err)
			}
		})
	}
}
