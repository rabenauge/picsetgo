package picsetgo

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"testing"
)

func TestImageImplementsStandardInterface(t *testing.T) {
	src := image.NewNRGBA64(image.Rect(3, 4, 5, 5))
	src.SetNRGBA64(3, 4, color.NRGBA64{R: 0x1234, G: 0x5678, B: 0x9abc, A: 0xcdef})
	wrapped := &Image{Image: src}
	var img image.Image = wrapped
	if img.Bounds() != src.Bounds() || img.ColorModel() != src.ColorModel() || img.At(3, 4) != src.At(3, 4) {
		t.Fatal("wrapper changed bounds, color model or 16-bit alpha pixel")
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBA64Model.Convert(decoded.At(0, 0)); got != src.At(3, 4) {
		t.Fatalf("PNG pixel=%v, want %v", got, src.At(3, 4))
	}
	palette := color.Palette{color.NRGBA{R: 91, A: 255}, color.NRGBA{B: 72, A: 128}}
	pal := &Image{Image: image.NewPaletted(image.Rect(0, 0, 1, 1), palette)}
	if !reflect.DeepEqual(pal.ColorModel(), palette) {
		t.Fatal("palette changed")
	}
}

func TestEmptyImageStandardInterface(t *testing.T) {
	for _, img := range []*Image{nil, {}} {
		if !img.Bounds().Empty() || img.ColorModel() != color.NRGBAModel || img.At(0, 0) != (color.NRGBA{}) {
			t.Fatal("empty image must be transparent with empty bounds")
		}
	}
}
