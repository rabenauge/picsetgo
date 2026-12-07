package blp

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

// A libjpeg-generated, 17×17 four-component stream with no Adobe header.
// B and A are gradients. G and R step at the last column and row and are
// subsampled 2:1 in both directions, including at the last partial MCU.
const rawBGRAJPEG = `/9j/2wBDAAEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEB
AQEBAQEBAQEBAQH/wAAUCAARABEEACIAAREAAhEAAyIA/8QAGAABAQEBAQAAAAAAAAAAAAAAAAoJCwj/
xAAcEAEAAAcBAAAAAAAAAAAAAAAACBhEZYOjweL/2gAOBAAAAQACAAMAAD8Ak7h/osfG4EP9Fj4w/h/o
sfG4EP8ARY+Jf2gCWuTa1afJJtatPlWBJtatPkk2tWny9+AOtQJP5NrVp8isCTa1afIlDh/osfG4EP8A
RY+A5K7nPtjAHvwB1qAAf//Z`

func TestJPEGRawBGRA(t *testing.T) {
	raw, err := base64.StdEncoding.DecodeString(rawBGRAJPEG)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		depth    int
		metadata string
	}{
		{"alpha", 8, ""},
		{"opaque", 0, ""},
		{"adobe transform ignored for BGRA", 8, "\xff\xee\x00\x0eAdobe\x00\x64\x00\x00\x00\x00\x02"},
		{"COM containing EOI bytes", 8, "\xff\xfe\x00\x04\xff\xd9"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			j := append([]byte{0xff, 0xd8}, tc.metadata...)
			j = append(j, raw[2:]...)
			const split = 37
			got, err := decodeJPEG(j[:split], j[split:], 17, 17, tc.depth)
			if err != nil {
				t.Fatal(err)
			}
			for y := 0; y < 17; y++ {
				for x := 0; x < 17; x++ {
					want := color.NRGBA{R: 160, G: 48, B: byte(15 + 7*x), A: byte(7 + 11*y)}
					if x == 16 {
						want.G = 229
					}
					if y == 16 {
						want.R = 20
					}
					if tc.depth == 0 {
						want.A = 255
					}
					if p := got.NRGBAAt(x, y); p != want {
						t.Fatalf("(%d,%d) = %v, want %v", x, y, p, want)
					}
				}
			}
		})
	}
}

func TestJPEGThreeComponents(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			src.SetRGBA(x, y, color.RGBA{R: 180, G: 103, B: 50, A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, src, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	got, err := decodeJPEG(nil, encoded.Bytes(), 8, 8, 0)
	if err != nil {
		t.Fatal(err)
	}
	p := got.NRGBAAt(0, 0)
	if p.R < 48 || p.R > 52 || p.G < 101 || p.G > 105 || p.B < 178 || p.B > 182 || p.A != 255 {
		t.Fatalf("decoded BGR = %v", p)
	}
}

func TestJPEGRejectsInvalidMip(t *testing.T) {
	j, err := base64.StdEncoding.DecodeString(rawBGRAJPEG)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name          string
		data          []byte
		width, height int
	}{
		{"mismatched dimensions", j, 1, 1},
		{"missing end marker", j[:len(j)-2], 17, 17},
		{"invalid signature", j[1:], 17, 17},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := decodeJPEG(nil, tc.data, tc.width, tc.height, 8); err == nil {
				t.Fatal("accepted invalid JPEG mip")
			}
		})
	}
}
