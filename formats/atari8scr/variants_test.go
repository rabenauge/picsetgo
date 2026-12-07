package atari8scr

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestScreenGlyphsAtCharacterAndScreenEdges(t *testing.T) {
	// Fixed ROM patterns, independent of the decoder's charset lookup.
	letterA := [8]byte{0, 0x18, 0x3c, 0x66, 0x66, 0x7e, 0x66, 0}
	heart := [8]byte{0, 0x36, 0x7f, 0x7f, 0x3e, 0x1c, 0x08, 0}
	rightArrow := [8]byte{0x10, 0x18, 0x1c, 0x1e, 0x1c, 0x18, 0x10, 0}
	glyphs := []struct {
		cell, x, y int
		code       byte
		rows       [8]byte
		inverse    bool
	}{
		{0, 0, 0, 0x21, letterA, false},
		{39, 312, 0, 0x7f, rightArrow, false},
		{40, 0, 8, 0x40, heart, false},
		{959, 312, 184, 0xff, rightArrow, true},
	}
	for _, size := range []int{960, 1024} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			data := make([]byte, size)
			wantPixels := make([]bool, 320*192)
			for _, g := range glyphs {
				data[g.cell] = g.code
				for y, bits := range g.rows {
					for x := 0; x < 8; x++ {
						wantPixels[(g.y+y)*320+g.x+x] = (bits&(0x80>>x) != 0) != g.inverse
					}
				}
			}
			for i := 960; i < len(data); i++ {
				data[i] = 0xff // padding must not become extra characters
			}
			original := bytes.Clone(data)
			decoded, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Format != "atari8-scr" || decoded.Meta["inverseVideo"] != true || decoded.Meta["columns"] != 40 || decoded.Meta["rows"] != 24 {
				t.Fatalf("format=%q metadata=%v", decoded.Format, decoded.Meta)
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
				if img.Bounds() != image.Rect(0, 0, 320, 192) {
					t.Fatalf("bounds=%v", img.Bounds())
				}
				for y := 0; y < 192; y++ {
					for x := 0; x < 320; x++ {
						want := color.NRGBA{A: 255}
						if wantPixels[y*320+x] {
							want = color.NRGBA{238, 238, 238, 255}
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

func TestAllScreenCodesHaveComplementaryInverseGlyphs(t *testing.T) {
	data := make([]byte, 960)
	for code := 0; code < 128; code++ {
		data[code*2] = byte(code)
		data[code*2+1] = byte(code) | 0x80
	}
	decoded, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	black := color.NRGBA{A: 255}
	white := color.NRGBA{238, 238, 238, 255}
	for code := 0; code < 128; code++ {
		x, y := (code%20)*16, (code/20)*8
		for py := 0; py < 8; py++ {
			for px := 0; px < 8; px++ {
				normal := color.NRGBAModel.Convert(decoded.Image.At(x+px, y+py))
				inverse := color.NRGBAModel.Convert(decoded.Image.At(x+8+px, y+py))
				if !((normal == black && inverse == white) || (normal == white && inverse == black)) {
					t.Fatalf("code=%02x pixel(%d,%d): normal=%v inverse=%v", code, px, py, normal, inverse)
				}
			}
		}
	}
}

func TestPaddingDoesNotSetInverseVideo(t *testing.T) {
	data := make([]byte, 1024)
	for i := 960; i < len(data); i++ {
		data[i] = 0xff
	}
	decoded, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Meta["inverseVideo"] != false {
		t.Fatalf("padding affected metadata: %v", decoded.Meta)
	}
	for y := 0; y < 192; y++ {
		for x := 0; x < 320; x++ {
			if got := color.NRGBAModel.Convert(decoded.Image.At(x, y)); got != (color.NRGBA{A: 255}) {
				t.Fatalf("padding affected pixel(%d,%d): %v", x, y, got)
			}
		}
	}
}

func TestRejectsScreenLengthsAroundBothVariants(t *testing.T) {
	for _, size := range []int{0, 1, 959, 961, 1023, 1025, 2048} {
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
