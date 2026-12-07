package koala

import (
	"image/color"
	"testing"
)

func TestDecodeKoalaPayload(t *testing.T) {
	data := make([]byte, payloadSize+2)
	data[0], data[1] = 0x00, 0x60
	off := 2

	// First cell, first row: bit pairs 00,01,10,11.
	data[off+0] = 0b00011011
	data[off+bitmapSize+0] = 0x23            // 01 -> red, 10 -> cyan
	data[off+bitmapSize+screenSize+0] = 0x05 // 11 -> green
	data[off+payloadSize-1] = 0x06           // 00 -> blue background

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Format != "koala" {
		t.Fatalf("format = %q", img.Format)
	}
	if img.Bounds().Dx() != 320 || img.Bounds().Dy() != 200 {
		t.Fatalf("bounds = %v", img.Bounds())
	}

	checks := []struct {
		x    int
		want color.Color
	}{
		{0, c64Palette()[6]},
		{2, c64Palette()[2]},
		{4, c64Palette()[3]},
		{6, c64Palette()[5]},
	}
	for _, c := range checks {
		if got := img.Image.At(c.x, 0); got != c.want {
			t.Fatalf("pixel %d = %#v, want %#v", c.x, got, c.want)
		}
	}
}
