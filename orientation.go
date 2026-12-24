package picsetgo

import (
	"image"
	"image/color"
	"maps"
	"slices"

	"github.com/rabenauge/picsetgo/internal/exiforient"
)

// AutoOrient returns a display view of a stored JPEG, MPO, TIFF, PNG or WebP
// image using the primary EXIF tag in the original file. It shares pixels
// with the source, preserving sample precision and straight alpha. Missing
// or invalid tags leave the image unchanged. For TIFF pages and individual MPO views use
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
	switch i.Image.(type) {
	case *orientedImage, *orientedFloatImage:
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
	v := &orientedImage{src, image.Rectangle{Max: size}, o}
	if hdr, ok := src.(floatRaster); ok {
		return &orientedFloatImage{v, hdr}
	}
	return v
}

func (v *orientedImage) Bounds() image.Rectangle { return v.bounds }
func (v *orientedImage) ColorModel() color.Model { return v.src.ColorModel() }
func (v *orientedImage) At(x, y int) color.Color {
	return v.src.At(v.sourceXY(x, y))
}

// Only expose floating-point samples when the original raster has them.
type orientedFloatImage struct {
	*orientedImage
	hdr floatRaster
}

func (v *orientedFloatImage) PremultipliedRGBAFloat32At(x, y int) (float32, float32, float32, float32) {
	return v.hdr.PremultipliedRGBAFloat32At(v.sourceXY(x, y))
}

func (v *orientedImage) sourceXY(x, y int) (int, int) {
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
	return b.Min.X + x, b.Min.Y + y
}
