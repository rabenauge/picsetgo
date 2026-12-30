// Package previewscale fits preview rasters into smaller pixel grids.
package previewscale

import (
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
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
		shrinkRow(dst, y, pixels, pixels, y0, y1, dx, fy)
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

// Fit preserves the original aspect ratio, including when a decoder
// rounds intermediate dimensions up to whole blocks.
func Fit(size, box image.Point) image.Point {
	if box.X <= 0 || box.Y <= 0 {
		return size
	}
	w, h := int64(size.X), int64(size.Y)
	if w > int64(box.X) || h > int64(box.Y) {
		if int64(min(box.X, imagelimit.MaxPixels))*h < int64(min(box.Y, imagelimit.MaxPixels))*w {
			h, w = max(1, h*int64(box.X)/w), int64(box.X)
		} else {
			w, h = max(1, w*int64(box.Y)/h), int64(box.Y)
		}
	}
	return image.Pt(int(w), int(h))
}

// Rows scales sequential straight-alpha samples with the same interpolation
// as Shrink. The decoder writes Current and may read Previous for prediction.
type Rows struct {
	Previous, Current *image.NRGBA
	Output            *image.NRGBA
	height, row, next int
	dx, dy            float64
}

func NewRows(src, dst image.Point) *Rows {
	line := image.Rect(0, 0, src.X, 1)
	return &Rows{Previous: image.NewNRGBA(line), Current: image.NewNRGBA(line),
		Output: image.NewNRGBA(image.Rectangle{Max: dst}), height: src.Y,
		dx: float64(src.X) / float64(dst.X), dy: float64(src.Y) / float64(dst.Y)}
}

// Needed reports whether the next output sample uses the current row.
// Callers may skip row-local transforms on other rows but must still Commit.
func (r *Rows) Needed() bool {
	if r.next == r.Output.Rect.Dy() {
		return false
	}
	y0, _, _ := sample(r.next, r.dy, 0, r.height)
	return y0 <= r.row
}

// Commit samples any output rows whose lower neighbor has just arrived.
func (r *Rows) Commit() {
	for r.next < r.Output.Rect.Dy() {
		y0, y1, fy := sample(r.next, r.dy, 0, r.height)
		if y1 > r.row {
			break
		}
		top := r.Previous
		if y0 == y1 {
			top = r.Current
		}
		shrinkRow(r.Output, r.next, top, r.Current, 0, 0, r.dx, fy)
		r.next++
	}
	r.Previous, r.Current = r.Current, r.Previous
	r.row++
}

func shrinkRow(dst *image.NRGBA, y int, top, bottom image.RGBA64Image, y0, y1 int, dx, fy float64) {
	bounds := top.Bounds()
	for x := range dst.Rect.Dx() {
		x0, x1, fx := sample(x, dx, bounds.Min.X, bounds.Max.X)
		a, b := top.RGBA64At(x0, y0), top.RGBA64At(x1, y0)
		c, d := bottom.RGBA64At(x0, y1), bottom.RGBA64At(x1, y1)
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
