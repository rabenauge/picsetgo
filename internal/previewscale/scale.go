// Package previewscale fits preview rasters into smaller pixel grids.
package previewscale

import (
	"image"
	"image/color"

	"golang.org/x/image/draw"
)

// Shrink scales a nonempty image down to size using ApproxBiLinear sampling.
// Each output dimension must be positive and no larger than the input.
func Shrink(src image.Image, size image.Point) *image.NRGBA {
	dst := image.NewNRGBA(image.Rectangle{Max: size})
	bounds := src.Bounds()
	switch src.(type) {
	case *image.YCbCr, *image.Gray:
		// These sources are always opaque. An RGBA view enables draw's
		// specialized scalers without scanning the input for transparency.
		draw.ApproxBiLinear.Scale((*image.RGBA)(dst), dst.Bounds(), src, bounds, draw.Src, nil)
		return dst
	}
	pixels, ok := src.(image.RGBA64Image)
	if !ok || size == bounds.Size() {
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, bounds, draw.Src, nil)
		return dst
	}

	// Keep premultiplied 16-bit samples through both interpolation steps.
	// SetRGBA64 unpremultiplies once without boxing colors at each pixel.
	dx := float64(bounds.Dx()) / float64(size.X)
	dy := float64(bounds.Dy()) / float64(size.Y)
	for y := range size.Y {
		y0, y1, fy := sample(y, dy, bounds.Min.Y, bounds.Max.Y)
		for x := range size.X {
			x0, x1, fx := sample(x, dx, bounds.Min.X, bounds.Max.X)
			a, b := pixels.RGBA64At(x0, y0), pixels.RGBA64At(x1, y0)
			c, d := pixels.RGBA64At(x0, y1), pixels.RGBA64At(x1, y1)
			v := color.RGBA64{
				R: blend(a.R, b.R, c.R, d.R, fx, fy),
				G: blend(a.G, b.G, c.G, d.G, fx, fy),
				B: blend(a.B, b.B, c.B, d.B, fx, fy),
				A: blend(a.A, b.A, c.A, d.A, fx, fy),
			}
			if v.A != 0 {
				dst.SetRGBA64(x, y, v)
			}
		}
	}
	return dst
}

func sample(i int, scale float64, lo, hi int) (int, int, float64) {
	p := float64((float64(i)+0.5)*scale) - 0.5
	first := lo + int(p)
	return first, min(first+1, hi-1), p - float64(int(p))
}

// Round each product separately to match draw.ApproxBiLinear even on FMA CPUs.
func blend(a, b, c, d uint16, x, y float64) uint16 {
	top := float64((1-x)*float64(a)) + float64(x*float64(b))
	bottom := float64((1-x)*float64(c)) + float64(x*float64(d))
	return uint16(float64((1-y)*top) + float64(y*bottom))
}
