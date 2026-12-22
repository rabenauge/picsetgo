package picsetgo

import (
	"image"
	"image/color"
	"maps"
	"slices"

	"github.com/rabenauge/picsetgo/internal/exiforient"
)

// AutoOrient returns a display view of a stored JPEG, TIFF, PNG or WebP
// image using the primary EXIF tag in the original file. It shares pixels
// with the source, preserving sample precision and straight alpha. Missing
// or invalid tags leave the image unchanged. For TIFF pages use
// [Collection.DecodeOriented]. Do not copy the original orientation to an export.
func (i *Image) AutoOrient(data []byte) *Image {
	if i == nil {
		return nil
	}
	return i.oriented(exiforient.Read(i.Format, data))
}

func (i *Image) oriented(o int) *Image {
	if o < 2 || o > 8 || i.Image == nil {
		return i
	}
	if _, ok := i.Image.(*orientedImage); ok {
		return i
	}
	out := *i
	out.Image = orientPixels(i.Image, o)
	if len(i.Frames) > 0 {
		out.Frames = slices.Clone(i.Frames)
		for j, f := range out.Frames {
			if f.Image != nil {
				out.Frames[j].Image = orientPixels(f.Image, o)
			}
		}
	}
	if i.Meta != nil {
		out.Meta = maps.Clone(i.Meta)
		out.Meta["width"], out.Meta["height"] = out.Bounds().Dx(), out.Bounds().Dy()
	}
	return &out
}

// Use an inverse coordinate map to avoid allocating a second full raster.
type orientedImage struct {
	src         image.Image
	bounds      image.Rectangle
	orientation int
}

func orientPixels(src image.Image, o int) image.Image {
	size := src.Bounds().Size()
	if o >= 5 {
		size.X, size.Y = size.Y, size.X
	}
	return &orientedImage{src, image.Rectangle{Max: size}, o}
}

func (v *orientedImage) Bounds() image.Rectangle { return v.bounds }
func (v *orientedImage) ColorModel() color.Model { return v.src.ColorModel() }
func (v *orientedImage) At(x, y int) color.Color {
	b := v.src.Bounds()
	if v.orientation >= 5 {
		x, y = y, x
	}
	switch v.orientation {
	case 2, 3, 7, 8:
		x = b.Dx() - 1 - x
	}
	switch v.orientation {
	case 3, 4, 6, 7:
		y = b.Dy() - 1 - y
	}
	return v.src.At(b.Min.X+x, b.Min.Y+y)
}
