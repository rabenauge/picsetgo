package iff

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestILBMTruecolorMaskPlaneAcrossWordBoundary(t *testing.T) {
	const width, height, rowBytes = 17, 2, 4
	const colorPlanes = 24
	const rowStride = (colorPlanes + 1) * rowBytes
	body := make([]byte, rowStride*height)
	want := map[image.Point]color.NRGBA{
		{X: 0, Y: 0}:  {R: 0x96, G: 0x35, B: 0xe2, A: 255},
		{X: 16, Y: 0}: {R: 0x11, G: 0x22, B: 0x33, A: 0},
		{X: 7, Y: 1}:  {R: 0x44, G: 0x55, B: 0x66, A: 0},
		{X: 8, Y: 1}:  {R: 0x01, G: 0xab, B: 0x7f, A: 255},
		{X: 16, Y: 1}: {R: 0xf0, G: 0x0f, B: 0x80, A: 255},
	}
	for point, c := range want {
		rowStart := point.Y * rowStride
		pixel := int(c.R) | int(c.G)<<8 | int(c.B)<<16
		setPixelValue(body[rowStart:], rowBytes, colorPlanes, point.X, pixel)
		if c.A != 0 {
			body[rowStart+colorPlanes*rowBytes+point.X/8] |= 1 << uint(7-point.X%8)
		}
	}
	data := makeIFFBitmapForTestWithMasking(t, "ILBM", width, height, colorPlanes, 1, 0, 0, 0, nil, body)
	original := bytes.Clone(data)
	decoded, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Format != "ilbm" || decoded.Meta["mode"] != "truecolor-24" || decoded.Meta["masking"] != 1 {
		t.Fatalf("format=%q metadata=%v", decoded.Format, decoded.Meta)
	}
	if decoded.Bounds() != image.Rect(0, 0, width, height) {
		t.Fatalf("bounds=%v", decoded.Bounds())
	}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			expected := want[image.Pt(x, y)]
			if got := color.NRGBAModel.Convert(decoded.Image.At(x, y)).(color.NRGBA); got != expected {
				t.Fatalf("pixel(%d,%d)=%#v, want %#v", x, y, got, expected)
			}
		}
	}
	if !bytes.Equal(data, original) {
		t.Fatal("Decode mutated input")
	}

	encoded, err := picsetgo.EncodePNG(decoded)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	if exported.Bounds() != decoded.Bounds() {
		t.Fatalf("PNG bounds=%v", exported.Bounds())
	}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			expected := want[image.Pt(x, y)]
			if got := color.NRGBAModel.Convert(exported.At(x, y)).(color.NRGBA); got != expected {
				t.Fatalf("PNG pixel(%d,%d)=%#v, want %#v", x, y, got, expected)
			}
		}
	}
}
