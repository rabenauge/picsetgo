package radiance

import (
	"image"
	"image/color"
	"math"
)

// HDRImage owns the four-byte RGBE or XYZE samples in top-left row order.
// Its image.Image view tone maps to 16-bit sRGB on demand.
type HDRImage struct {
	bounds    image.Rectangle
	header    header
	pixels    []pixel
	linearRGB matrix
}

func (p *HDRImage) Bounds() image.Rectangle { return p.bounds }
func (p *HDRImage) ColorModel() color.Model { return color.NRGBA64Model }

// NativeAt returns the stored linear RGB or CIE XYZ values before undoing
// exposure and color correction, or zero outside Bounds.
func (p *HDRImage) NativeAt(x, y int) (c0, c1, c2 float64) {
	if !image.Pt(x, y).In(p.bounds) {
		return
	}
	c := pixelSamples(p.pixels[y*p.bounds.Dx()+x])
	return c[0], c[1], c[2]
}

// RGBAFloat32At returns exposure-corrected, scene-linear sRGB with alpha 1
// inside Bounds. NativeAt can be used to read the original color components.
func (p *HDRImage) RGBAFloat32At(x, y int) (r, g, b, a float32) {
	if !image.Pt(x, y).In(p.bounds) {
		return
	}
	v := pixelSamples(p.pixels[y*p.bounds.Dx()+x])
	for i := range v {
		v[i] /= p.header.correction[i]
	}
	v = p.linearRGB.apply(v)
	for i := range v {
		v[i] /= p.header.exposure
		if p.header.Encoding == xyzeFormat {
			v[i] /= luminousEfficacy
		}
		if math.IsNaN(v[i]) {
			v[i] = 0
		}
		v[i] = max(-math.MaxFloat32, min(math.MaxFloat32, v[i]))
	}
	return float32(v[0]), float32(v[1]), float32(v[2]), 1
}

// PremultipliedRGBAFloat32At exposes the linear samples to HDR encoders.
func (p *HDRImage) PremultipliedRGBAFloat32At(x, y int) (r, g, b, a float32) {
	return p.RGBAFloat32At(x, y)
}

func (p *HDRImage) At(x, y int) color.Color {
	r, g, b, a := p.RGBAFloat32At(x, y)
	if a == 0 {
		return color.NRGBA64{}
	}
	red, green, blue := float64(max(r, 0)), float64(max(g, 0)), float64(max(b, 0))
	luminance := 1 + .2126*red + .7152*green + .0722*blue
	return color.NRGBA64{R: previewSample(red / luminance), G: previewSample(green / luminance),
		B: previewSample(blue / luminance), A: 65535}
}

type pixel = [4]byte

func pixelSamples(p pixel) [3]float64 {
	if p[3] == 0 {
		return [3]float64{}
	}
	scale := math.Ldexp(1, int(p[3])-136)
	return [3]float64{(float64(p[0]) + .5) * scale, (float64(p[1]) + .5) * scale, (float64(p[2]) + .5) * scale}
}
