// Package iconrender renders square renditions for icon containers.
package iconrender

import (
	"image"

	"golang.org/x/image/draw"
)

// Square fits the source bounds into a square, centering it on transparent padding.
// The caller must validate the source dimensions and supply a positive side.
func Square(src image.Image, bounds image.Rectangle, side int) *image.NRGBA {
	width, height := int64(bounds.Dx()), int64(bounds.Dy())
	longest := max(width, height)
	x := max(1, int((int64(side)*width+longest/2)/longest))
	y := max(1, int((int64(side)*height+longest/2)/longest))
	offset := image.Pt((side-x)/2, (side-y)/2)
	area := image.Rectangle{Min: offset, Max: offset.Add(image.Pt(x, y))}
	pixels := image.NewNRGBA(image.Rect(0, 0, side, side))
	if x == bounds.Dx() && y == bounds.Dy() {
		draw.Draw(pixels, area, src, bounds.Min, draw.Src)
	} else {
		draw.ApproxBiLinear.Scale(pixels, area, src, bounds, draw.Src, nil)
	}
	return pixels
}
