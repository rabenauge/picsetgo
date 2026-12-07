package openexr

import (
	"image"
	"image/color"
	"math"
)

// FloatImage retains the selected OpenEXR channels as linear, premultiplied
// float32 samples, including negative, HDR and non-finite values. HALF samples
// convert exactly to float32. Bounds are normalized to (0,0); the original
// data/display windows remain in picsetgo.Image.Meta. The channel slices are
// owned by the caller; R/G/B alias each other for luminance images. Nil A means
// opaque. Do not mutate the slices concurrently with reading or exporting.
//
// The image.Image view is a 16-bit SDR preview: unpremultiply, clamp negative
// and non-finite colors to zero, apply luminance Reinhard and the sRGB transfer.
// Alpha is clamped to [0,1]; non-finite alpha becomes zero. Native samples are
// unchanged. No primaries conversion is performed; the preview assumes linear
// sRGB/Rec.709 primaries. Use RGBAFloat32At or the planes for HDR processing.
type FloatImage struct {
	Rect       image.Rectangle
	R, G, B, A []float32
}

func (p *FloatImage) Bounds() image.Rectangle { return p.Rect }
func (p *FloatImage) ColorModel() color.Model { return color.NRGBA64Model }

// RGBAFloat32At returns native premultiplied samples, or zero outside Bounds.
func (p *FloatImage) RGBAFloat32At(x, y int) (r, g, b, a float32) {
	if !image.Pt(x, y).In(p.Rect) {
		return
	}
	i := (y-p.Rect.Min.Y)*p.Rect.Dx() + x - p.Rect.Min.X
	a = 1
	if p.A != nil {
		a = p.A[i]
	}
	return p.R[i], p.G[i], p.B[i], a
}

// PremultipliedRGBAFloat32At exposes linear associated samples to HDR encoders.
func (p *FloatImage) PremultipliedRGBAFloat32At(x, y int) (r, g, b, a float32) {
	return p.RGBAFloat32At(x, y)
}

func (p *FloatImage) At(x, y int) color.Color {
	r, g, b, a := p.RGBAFloat32At(x, y)
	alpha := float64(a)
	if math.IsNaN(alpha) || math.IsInf(alpha, 0) || alpha <= 0 {
		return color.NRGBA64{}
	}
	alpha = min(alpha, 1)
	rgb := [3]float64{float64(r) / float64(a), float64(g) / float64(a), float64(b) / float64(a)}
	for i, v := range rgb {
		if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			rgb[i] = 0
		}
	}
	denominator := 1 + 0.2126*rgb[0] + 0.7152*rgb[1] + 0.0722*rgb[2]
	for i, v := range rgb {
		v = min(v/denominator, 1)
		if v <= 0.0031308 {
			v *= 12.92
		} else {
			v = 1.055*math.Pow(v, 1/2.4) - 0.055
		}
		rgb[i] = v
	}
	return color.NRGBA64{R: uint16(math.Round(rgb[0] * 65535)), G: uint16(math.Round(rgb[1] * 65535)), B: uint16(math.Round(rgb[2] * 65535)), A: uint16(math.Round(alpha * 65535))}
}
