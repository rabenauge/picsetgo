package texturebc

import (
	"image"
	"image/color"
	"math"
)

// FloatImage retains the native BC6H RGB samples as interleaved IEEE 754
// binary16 bits in row-major order. RGBAFloat32At expands them exactly.
//
// The image.Image view is a 16-bit SDR preview. It assumes linear sRGB/Rec.709
// primaries and uses luminance Reinhard tone mapping followed by the sRGB
// transfer function. Use Pix or RGBAFloat32At for HDR processing.
type FloatImage struct {
	Pix  []uint16
	Rect image.Rectangle
}

func (p *FloatImage) Bounds() image.Rectangle { return p.Rect }
func (p *FloatImage) ColorModel() color.Model { return color.NRGBA64Model }

// RGBAFloat32At returns opaque native RGB samples with alpha 1, or transparent
// black outside Bounds.
func (p *FloatImage) RGBAFloat32At(x, y int) (r, g, b, a float32) {
	if !image.Pt(x, y).In(p.Rect) {
		return 0, 0, 0, 0
	}
	i := 3 * ((y-p.Rect.Min.Y)*p.Rect.Dx() + (x - p.Rect.Min.X))
	return HalfToFloat32(p.Pix[i]), HalfToFloat32(p.Pix[i+1]), HalfToFloat32(p.Pix[i+2]), 1
}

// PremultipliedRGBAFloat32At returns native linear samples for HDR export.
// BC6H is opaque, so its straight and associated samples are equal.
func (p *FloatImage) PremultipliedRGBAFloat32At(x, y int) (r, g, b, a float32) {
	return p.RGBAFloat32At(x, y)
}

func (p *FloatImage) At(x, y int) color.Color {
	r, g, b, a := p.RGBAFloat32At(x, y)
	return FloatPreview(r, g, b, a, false)
}

// FloatPreview converts scene-linear Rec.709 samples to a tone-mapped sRGB
// preview. Associated RGB is unpremultiplied in float64 before tone mapping.
func FloatPreview(r, g, b, a float32, premultiplied bool) color.NRGBA64 {
	alpha := float64(a)
	if alpha <= 0 || math.IsNaN(alpha) || math.IsInf(alpha, 0) {
		return color.NRGBA64{}
	}

	rgb := [3]float64{float64(r), float64(g), float64(b)}
	for i, v := range rgb {
		if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			rgb[i] = 0
		} else if premultiplied {
			rgb[i] = v / alpha
		}
	}
	denominator := 1 + 0.2126*rgb[0] + 0.7152*rgb[1] + 0.0722*rgb[2]
	var preview [3]uint16
	for i, v := range rgb {
		v = min(v/denominator, 1)
		if v <= 0.0031308 {
			v *= 12.92
		} else {
			v = 1.055*math.Pow(v, 1/2.4) - 0.055
		}
		preview[i] = uint16(math.Round(v * 65535))
	}
	return color.NRGBA64{R: preview[0], G: preview[1], B: preview[2], A: uint16(math.Round(min(alpha, 1) * 65535))}
}

// HalfToFloat32 expands IEEE 754 binary16 bits without rounding.
func HalfToFloat32(half uint16) float32 {
	sign := uint32(half&0x8000) << 16
	mantissa := uint32(half & 0x03ff)
	exponent := uint32(half>>10) & 0x1f
	switch exponent {
	case 0:
		return math.Float32frombits(sign | math.Float32bits(float32(mantissa)*0x1p-24))
	case 0x1f:
		return math.Float32frombits(sign | 0x7f800000 | mantissa<<13)
	default:
		// The binary32 exponent bias is 112 greater than binary16's.
		return math.Float32frombits(sign | (exponent+112)<<23 | mantissa<<13)
	}
}
