package iff

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestACBMByteRun1ColorPlanesAndMask(t *testing.T) {
	// ABIT stores complete planes, while ILBM stores the planes of each row
	// together. Two rows and a width across the 16-pixel boundary expose a
	// mistaken row or plane offset after decompression.
	body := []byte{
		0x80, 0, 0x80, 0, // color plane 0, row 0: x=0 and x=16
		0x80, 0, 0, 0, // color plane 0, row 1: x=0
		0, 0, 0x80, 0, // color plane 1, row 0: x=16
		0x40, 0, 0, 0, // color plane 1, row 1: x=1
		0x80, 0, 0x80, 0, // mask, row 0: x=0 and x=16 opaque
		0x40, 0, 0, 0, // mask, row 1: only x=1 opaque
	}
	compressed := []byte{0x80} // ByteRun1 no-op
	for offset := 0; offset < len(body); offset += 4 {
		compressed = append(compressed, 3) // four literal bytes
		compressed = append(compressed, body[offset:offset+4]...)
	}
	palette := []byte{0, 0, 0, 255, 0, 0, 0, 255, 0, 0, 0, 255}
	data := makeIFFBitmapForTestWithMasking(t, "ACBM", 17, 2, 2, 1, 0, 0, 1, palette, compressed)
	original := bytes.Clone(data)
	decoded, err := (ACBMDecoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Format != "acbm" || decoded.Meta["compression"] != 1 || decoded.Meta["masking"] != 1 {
		t.Fatalf("format=%q metadata=%v", decoded.Format, decoded.Meta)
	}
	if decoded.Bounds() != image.Rect(0, 0, 17, 2) {
		t.Fatalf("bounds=%v", decoded.Bounds())
	}
	want := map[image.Point]color.NRGBA{
		{X: 0, Y: 0}:  {R: 255, A: 255},
		{X: 16, Y: 0}: {B: 255, A: 255},
		{X: 0, Y: 1}:  {R: 255, A: 0},
		{X: 1, Y: 1}:  {G: 255, A: 255},
	}
	for y := 0; y < 2; y++ {
		for x := 0; x < 17; x++ {
			expected := want[image.Pt(x, y)]
			if got := color.NRGBAModel.Convert(decoded.Image.At(x, y)).(color.NRGBA); got != expected {
				t.Fatalf("pixel(%d,%d)=%#v, want %#v", x, y, got, expected)
			}
		}
	}
	if !bytes.Equal(data, original) {
		t.Fatal("Decode mutated input")
	}
}
