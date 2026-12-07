package dds

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func TestFloatImageNativeSamplesAndPreview(t *testing.T) {
	p := &FloatImage{
		Rect: image.Rect(4, 6, 6, 8),
		Pix: []uint16{
			0xc000, 0x4400, 0x0001, // negative, HDR, and smallest subnormal
			0x7c00, 0x7e11, 0xbc00, // positive infinity, NaN, and negative
			0x8000, 0xfe00, 0xfc00, // negative zero, negative NaN and infinity
			0x3c00, 0x4400, 0x0000, // saturated red/green HDR sample
		},
	}
	var preview image.Image = p
	if preview.Bounds() != image.Rect(4, 6, 6, 8) || preview.ColorModel() != color.NRGBA64Model {
		t.Fatalf("preview bounds %v, model %v", preview.Bounds(), preview.ColorModel())
	}
	r, g, b, a := p.RGBAFloat32At(4, 6)
	if r != -2 || g != 4 || b != 0x1p-24 || a != 1 {
		t.Errorf("native sample = (%g, %g, %g, %g), want (-2, 4, 2^-24, 1)", r, g, b, a)
	}
	r, g, b, a = p.RGBAFloat32At(5, 6)
	if !math.IsInf(float64(r), 1) || !math.IsNaN(float64(g)) || b != -1 || a != 1 {
		t.Errorf("native sample = (%g, %g, %g, %g), want (+Inf, NaN, -1, 1)", r, g, b, a)
	}
	r, g, b, a = p.RGBAFloat32At(4, 7)
	if math.Float32bits(r) != 1<<31 || !math.IsNaN(float64(g)) || !math.IsInf(float64(b), -1) || a != 1 {
		t.Errorf("native sample = (%g, %g, %g, %g), want (-0, NaN, -Inf, 1)", r, g, b, a)
	}
	r, g, b, a = p.RGBAFloat32At(3, 6)
	if r != 0 || g != 0 || b != 0 || a != 0 {
		t.Errorf("out-of-bounds native sample = (%g, %g, %g, %g)", r, g, b, a)
	}
	if got := preview.At(3, 6); got != (color.NRGBA64{}) {
		t.Errorf("out-of-bounds preview sample = %v, want transparent black", got)
	}
	if got := preview.At(5, 6); got != (color.NRGBA64{A: 65535}) {
		t.Errorf("nonfinite and negative preview sample = %v, want opaque black", got)
	}
	want := color.NRGBA64{R: 34906, G: 65013, A: 65535}
	if got := preview.At(5, 7); got != want {
		t.Errorf("HDR preview sample = %v, want %v", got, want)
	}
}
