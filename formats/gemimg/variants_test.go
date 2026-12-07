package gemimg

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestGEMIMGWordPaddingPaletteAndPNG(t *testing.T) {
	palette := make([]byte, 48)
	copy(palette[1*3:], []byte{63, 0, 0})
	copy(palette[2*3:], []byte{0, 64, 0})
	copy(palette[4*3:], []byte{0, 0, 255})
	copy(palette[8*3:], []byte{1, 2, 3})
	copy(palette[15*3:], []byte{200, 63, 64})

	for _, tc := range []struct {
		name   string
		width  int
		body   []byte
		pixels map[image.Point]color.NRGBA
	}{
		{
			name:  "one pixel per row",
			width: 1,
			// Each plane occupies a full 16-bit word. Unused bits are set
			// so they cannot accidentally become pixels on the next row.
			body: []byte{
				0xff, 0xff, 0x7f, 0xff, 0x7f, 0xff, 0x7f, 0xff,
				0x7f, 0xff, 0x7f, 0xff, 0x7f, 0xff, 0xff, 0xff,
			},
			pixels: map[image.Point]color.NRGBA{
				{0, 0}: {R: 255, A: 255},
				{0, 1}: {R: 4, G: 8, B: 12, A: 255},
			},
		},
		{
			name:  "seventeen pixels cross word boundary",
			width: 17,
			body: []byte{
				0x80, 0x00, 0x7f, 0xff, // row 0, plane 0: x=0
				0x00, 0x01, 0x7f, 0xff, // row 0, plane 1: x=15
				0x00, 0x00, 0xff, 0xff, // row 0, plane 2: x=16
				0x00, 0x00, 0x7f, 0xff, // row 0, plane 3
				0x00, 0x00, 0xff, 0xff, // row 1, plane 0: x=16
				0x00, 0x00, 0xff, 0xff, // row 1, plane 1: x=16
				0x00, 0x00, 0xff, 0xff, // row 1, plane 2: x=16
				0x80, 0x00, 0xff, 0xff, // row 1, plane 3: x=0,16
			},
			pixels: map[image.Point]color.NRGBA{
				{0, 0}:  {R: 255, A: 255},
				{15, 0}: {G: 64, A: 255},
				{16, 0}: {B: 255, A: 255},
				{0, 1}:  {R: 4, G: 8, B: 12, A: 255},
				{16, 1}: {R: 200, G: 255, B: 64, A: 255},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := make([]byte, 52, 52+len(tc.body))
			binary.BigEndian.PutUint16(data[0:2], uint16(tc.width))
			binary.BigEndian.PutUint16(data[2:4], 2)
			copy(data[4:], palette)
			data = append(data, tc.body...)
			original := bytes.Clone(data)

			decoded, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Bounds() != image.Rect(0, 0, tc.width, 2) {
				t.Fatalf("bounds = %v", decoded.Bounds())
			}
			if decoded.Meta["width"] != tc.width || decoded.Meta["height"] != 2 || decoded.Meta["palette"] != 16 || decoded.Meta["depth"] != 4 {
				t.Fatalf("metadata = %v", decoded.Meta)
			}
			encoded, err := picsetgo.EncodePNG(decoded)
			if err != nil {
				t.Fatal(err)
			}
			exported, err := png.Decode(bytes.NewReader(encoded))
			if err != nil {
				t.Fatal(err)
			}
			for stage, img := range map[string]image.Image{"decoded": decoded.Image, "PNG": exported} {
				for y := 0; y < 2; y++ {
					for x := 0; x < tc.width; x++ {
						want, ok := tc.pixels[image.Pt(x, y)]
						if !ok {
							want = color.NRGBA{A: 255}
						}
						if got := color.NRGBAModel.Convert(img.At(x, y)); got != want {
							t.Fatalf("%s pixel(%d,%d) = %v, want %v", stage, x, y, got, want)
						}
					}
				}
			}
			if !bytes.Equal(data, original) {
				t.Fatal("decode or export changed input")
			}
		})
	}
}

func TestGEMIMGRejectsInvalidDimensionsAndLengths(t *testing.T) {
	valid := make([]byte, 60) // 1x1, four planes with one 16-bit word each.
	binary.BigEndian.PutUint16(valid[0:2], 1)
	binary.BigEndian.PutUint16(valid[2:4], 1)
	for length := 0; length < len(valid); length++ {
		if (Decoder{}).Match(valid[:length]) {
			t.Fatalf("matched truncated input of %d bytes", length)
		}
		if img, err := (Decoder{}).Decode(valid[:length]); err == nil || img != nil {
			t.Fatalf("Decode(%d bytes) = (%v, %v), want nil image and error", length, img, err)
		}
	}
	if !(Decoder{}).Match(valid) {
		t.Fatal("valid 1x1 image did not match")
	}
	for _, tc := range []struct {
		name          string
		width, height uint16
		extraByte     bool
	}{
		{"extra byte", 1, 1, true},
		{"zero width", 0, 1, false},
		{"zero height", 1, 0, false},
		{"width above limit", 2049, 1, false},
		{"height above limit", 1, 2049, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := bytes.Clone(valid)
			binary.BigEndian.PutUint16(data[0:2], tc.width)
			binary.BigEndian.PutUint16(data[2:4], tc.height)
			if tc.extraByte {
				data = append(data, 0)
			}
			if (Decoder{}).Match(data) {
				t.Fatal("invalid image matched")
			}
			if img, err := (Decoder{}).Decode(data); err == nil || img != nil {
				t.Fatalf("Decode = (%v, %v), want nil image and error", img, err)
			}
		})
	}
}
