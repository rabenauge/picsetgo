package artstudio

import (
	"image/color"
	"testing"
)

func TestDecodeArtStudioPRG(t *testing.T) {
	data := make([]byte, payloadSize+2)
	data[0], data[1] = 0x00, 0x20
	off := 2

	data[off+0] = 0b10000000       // first pixel set, rest clear
	data[off+bitmapSize+0] = 0x16  // set bit -> white, clear bit -> blue
	data[off+payloadSize-1] = 0x08 // orange border

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Format != "artstudio" {
		t.Fatalf("format = %q", img.Format)
	}
	if img.Bounds().Dx() != 320 || img.Bounds().Dy() != 200 {
		t.Fatalf("bounds = %v", img.Bounds())
	}
	if img.Meta["loadAddress"] != "$2000" {
		t.Fatalf("loadAddress = %v", img.Meta["loadAddress"])
	}
	if img.Meta["borderColor"] != 8 {
		t.Fatalf("borderColor = %v", img.Meta["borderColor"])
	}

	checks := []struct {
		x    int
		want color.Color
	}{
		{0, c64Palette()[1]},
		{1, c64Palette()[6]},
	}
	for _, c := range checks {
		if got := img.Image.At(c.x, 0); got != c.want {
			t.Fatalf("pixel %d = %#v, want %#v", c.x, got, c.want)
		}
	}
}

func TestDecodeArtStudioWithoutBorder(t *testing.T) {
	data := make([]byte, payloadNoBorder)
	data[0] = 0xff
	data[bitmapSize] = 0x25 // set bit -> red, clear bit -> green

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Meta["hasBorder"] != false {
		t.Fatalf("hasBorder = %v", img.Meta["hasBorder"])
	}
	if got := img.Image.At(7, 0); got != c64Palette()[2] {
		t.Fatalf("pixel 7 = %#v", got)
	}
}
