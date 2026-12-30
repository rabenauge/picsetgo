package rasterconvert

import (
	"image"
	"image/color"
)

// Straight64 unpremultiplies once at the source's full precision.
func Straight64(c color.RGBA64) color.NRGBA64 {
	a := uint32(c.A)
	if a == 0 {
		return color.NRGBA64{}
	}
	if a == 65535 {
		return color.NRGBA64(c)
	}
	return color.NRGBA64{R: uint16(uint32(c.R) * 65535 / a), G: uint16(uint32(c.G) * 65535 / a), B: uint16(uint32(c.B) * 65535 / a), A: c.A}
}

// Expand preserves hidden RGB and maps both channel endpoints exactly.
func Expand(c color.NRGBA) color.NRGBA64 {
	return color.NRGBA64{R: uint16(c.R) * 257, G: uint16(c.G) * 257, B: uint16(c.B) * 257, A: uint16(c.A) * 257}
}

// StraightAt keeps non-premultiplied samples, even at alpha zero.
func StraightAt(img image.Image, x, y int) color.NRGBA64 {
	switch p := img.(type) {
	case *image.NRGBA64:
		return p.NRGBA64At(x, y)
	case *image.NRGBA:
		return Expand(p.NRGBAAt(x, y))
	case *image.Gray, *image.Gray16, *image.RGBA, *image.RGBA64, *image.YCbCr:
		return Straight64(p.(image.RGBA64Image).RGBA64At(x, y))
	}
	c := img.At(x, y)
	if n, ok := c.(color.NRGBA); ok {
		return Expand(n)
	}
	return color.NRGBA64Model.Convert(c).(color.NRGBA64)
}

// Narrow takes the high byte of each straight channel, including hidden RGB.
func Narrow(c color.NRGBA64) color.NRGBA {
	return color.NRGBA{R: byte(c.R >> 8), G: byte(c.G >> 8), B: byte(c.B >> 8), A: byte(c.A >> 8)}
}
