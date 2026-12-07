package sixel

import (
	"image/color"
	"testing"
)

func TestDecodeSixelSinglePixel(t *testing.T) {
	data := []byte("\x1BPq#1;2;100;0;0@\x1B\\")
	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "sixel" {
		t.Fatalf("unexpected format: %s", img.Format)
	}
	if img.Bounds().Dx() != 1 || img.Bounds().Dy() != 6 {
		t.Fatalf("unexpected bounds: %v", img.Bounds())
	}
	got := color.RGBAModel.Convert(img.Image.At(0, 0)).(color.RGBA)
	if got != (color.RGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("pixel(0,0) = %v, want %v", got, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	}
	for y := 1; y < 6; y++ {
		got := color.RGBAModel.Convert(img.Image.At(0, y)).(color.RGBA)
		if got.A != 0 {
			t.Fatalf("expected transparent pixel at (0,%d), got %v", y, got)
		}
	}
}

func TestDecodeRejectsOversizedRepeat(t *testing.T) {
	if _, err := (Decoder{}).Decode([]byte("!16666668?")); err == nil {
		t.Fatal("Decode accepted oversized repeat")
	}
}
