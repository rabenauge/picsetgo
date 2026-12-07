package tga

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestAlphaSurvivesPNGExport(t *testing.T) {
	for _, tc := range []struct {
		name          string
		kind, depth   byte
		paletteLength int
		paletteDepth  byte
		data          []byte
		want          color.NRGBA
	}{
		{"truecolor", 2, 32, 0, 0, []byte{67, 45, 123, 128}, color.NRGBA{123, 45, 67, 128}},
		{"transparent truecolor", 2, 32, 0, 0, []byte{56, 34, 12, 0}, color.NRGBA{12, 34, 56, 0}},
		{"grayscale", 3, 16, 0, 0, []byte{100, 128}, color.NRGBA{100, 100, 100, 128}},
		{"palette", 1, 8, 1, 32, []byte{67, 45, 123, 128, 0}, color.NRGBA{123, 45, 67, 128}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := append(makeTGAHeader(tc.kind, 1, 1, tc.depth, 0x28, tc.paletteLength, tc.paletteDepth), tc.data...)
			decoded, err := (Decoder{}).Decode(b)
			if err != nil {
				t.Fatal(err)
			}
			if got := color.NRGBAModel.Convert(decoded.Image.At(0, 0)); got != tc.want {
				t.Fatalf("decoded=%v want %v", got, tc.want)
			}
			encoded, err := picsetgo.EncodePNG(decoded)
			if err != nil {
				t.Fatal(err)
			}
			out, err := png.Decode(bytes.NewReader(encoded))
			if err != nil {
				t.Fatal(err)
			}
			if got := color.NRGBAModel.Convert(out.At(0, 0)); got != tc.want {
				t.Fatalf("PNG=%v want %v", got, tc.want)
			}
		})
	}
}

func TestAllTGAOrientations(t *testing.T) {
	want := []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 255}, {B: 255, A: 255}, {R: 255, G: 255, B: 255, A: 255}}
	for _, tc := range []struct {
		descriptor byte
		order      []int
	}{{0, []int{2, 3, 0, 1}}, {0x10, []int{3, 2, 1, 0}}, {0x20, []int{0, 1, 2, 3}}, {0x30, []int{1, 0, 3, 2}}} {
		t.Run(fmt.Sprintf("%02x", tc.descriptor), func(t *testing.T) {
			b := makeTGAHeader(2, 2, 2, 24, tc.descriptor, 0, 0)
			for _, i := range tc.order {
				c := want[i]
				b = append(b, c.B, c.G, c.R)
			}
			img, err := (Decoder{}).Decode(b)
			if err != nil {
				t.Fatal(err)
			}
			for i, c := range want {
				if got := color.NRGBAModel.Convert(img.Image.At(i%2, i/2)); got != c {
					t.Fatalf("pixel%d=%v want %v", i, got, c)
				}
			}
		})
	}
}

func TestTGARejectsMalformedRLE(t *testing.T) {
	for name, packet := range map[string][]byte{
		"repeat exceeds image": {0x81, 0, 0, 255},
		"raw exceeds image":    {0x01, 0, 0, 255, 0, 255, 0},
		"repeat missing pixel": {0x80, 0, 0},
		"raw missing pixel":    {0x00, 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := (Decoder{}).Decode(append(makeTGAHeader(10, 1, 1, 24, 0x20, 0, 0), packet...)); err == nil {
				t.Fatal("accepted invalid TGA RLE")
			}
		})
	}
}
