package zxspectrum

import (
	"image/color"
	"testing"
)

func TestDecodeSCR(t *testing.T) {
	data := make([]byte, screenSize)
	data[bitmapOffset(0, 0)] = 0b10000000
	data[bitmapSize+attributeOffset(0, 0)] = 0x0a // ink red, paper blue

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Format != "zxspectrum-scr" {
		t.Fatalf("format = %q", img.Format)
	}
	if img.Bounds().Dx() != width || img.Bounds().Dy() != height {
		t.Fatalf("bounds = %v", img.Bounds())
	}
	if img.Meta["hasFlash"] != false {
		t.Fatalf("hasFlash = %v", img.Meta["hasFlash"])
	}

	checks := []struct {
		x    int
		y    int
		want color.Color
	}{
		{0, 0, spectrumPalette()[2]},
		{1, 0, spectrumPalette()[1]},
	}
	for _, c := range checks {
		if got := img.Image.At(c.x, c.y); got != c.want {
			t.Fatalf("pixel(%d,%d) = %#v, want %#v", c.x, c.y, got, c.want)
		}
	}
}

func TestDecodeSCRBitmapLayout(t *testing.T) {
	data := make([]byte, screenSize)
	data[bitmapOffset(8, 0)] = 0b10000000
	data[bitmapSize+attributeOffset(8, 0)] = 0x46 // bright yellow ink, black paper

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if got := img.Image.At(0, 8); got != spectrumPalette()[14] {
		t.Fatalf("pixel(0,8) = %#v, want %#v", got, spectrumPalette()[14])
	}
	if got := img.Image.At(0, 0); got != spectrumPalette()[0] {
		t.Fatalf("pixel(0,0) = %#v, want %#v", got, spectrumPalette()[0])
	}
}

func TestDecodeSCRFlashFrames(t *testing.T) {
	data := make([]byte, screenSize)
	data[bitmapOffset(0, 0)] = 0b10000000
	data[bitmapSize+attributeOffset(0, 0)] = 0x80 | 0x0a // flash, ink red, paper blue

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Meta["hasFlash"] != true {
		t.Fatalf("hasFlash = %v", img.Meta["hasFlash"])
	}
	if len(img.Frames) != 2 {
		t.Fatalf("frame count = %d, want 2", len(img.Frames))
	}
	if got := img.Frames[0].Image.At(0, 0); got != spectrumPalette()[2] {
		t.Fatalf("frame 0 pixel = %#v", got)
	}
	if got := img.Frames[1].Image.At(0, 0); got != spectrumPalette()[1] {
		t.Fatalf("frame 1 pixel = %#v", got)
	}
}

func TestDecodeSCRRejectsWrongSize(t *testing.T) {
	if (Decoder{}).Match(make([]byte, screenSize-1)) {
		t.Fatal("Match accepted short data")
	}
	if _, err := (Decoder{}).Decode(make([]byte, screenSize-1)); err == nil {
		t.Fatal("Decode accepted short data")
	}
}
