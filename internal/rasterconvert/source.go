// Package rasterconvert implements bounded deterministic RGB palette conversion.
// Callers reserve owned/scratch storage before invoking the synchronous helpers.
package rasterconvert

import (
	"context"
	"errors"
	"image"
	"image/color"
	"reflect"
)

type Source struct {
	Image         image.Image
	Bounds        image.Rectangle
	Width, Height int
	Nearest       bool
	Background    color.NRGBA
	direct        interface{ NRGBAAt(int, int) color.NRGBA }
}

func New(ctx context.Context, img image.Image, maxPixels int64, maxAxis int) (Source, error) {
	if ctx == nil {
		return Source{}, errors.New("missing conversion context")
	}
	if e := ctx.Err(); e != nil {
		return Source{}, e
	}
	if img == nil {
		return Source{}, errors.New("missing source image")
	}
	v := reflect.ValueOf(img)
	switch v.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Interface, reflect.Func, reflect.Chan:
		if v.IsNil() {
			return Source{}, errors.New("nil source image")
		}
	}
	if live, ok := img.(interface{ Valid() bool }); ok && !live.Valid() {
		return Source{}, errors.New("source snapshot is closed")
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 1 || h < 1 || w > maxAxis || h > maxAxis || int64(w)*int64(h) > maxPixels {
		return Source{}, errors.New("invalid or oversized source geometry")
	}
	s := Source{Image: img, Bounds: b, Width: w, Height: h, Background: color.NRGBA{A: 255}}
	s.direct, _ = img.(interface{ NRGBAAt(int, int) color.NRGBA })
	return s, nil
}
func (s Source) Pixel(x, y int) (color.NRGBA, error) {
	w, h := s.Bounds.Dx(), s.Bounds.Dy()
	if s.Nearest {
		x = min(w-1, x*w/s.Width)
		y = min(h-1, y*h/s.Height)
	} else if x >= w || y >= h {
		return s.Background, nil
	}
	x += s.Bounds.Min.X
	y += s.Bounds.Min.Y
	if s.direct != nil {
		return s.direct.NRGBAAt(x, y), nil
	}
	if p, ok := s.Image.(*image.Paletted); ok && int(p.ColorIndexAt(x, y)) >= len(p.Palette) {
		return color.NRGBA{}, errors.New("source pixel references a missing palette entry")
	}
	c := s.Image.At(x, y)
	if c == nil {
		return color.NRGBA{}, errors.New("nil source color")
	}
	v := reflect.ValueOf(c)
	if v.Kind() == reflect.Pointer && v.IsNil() {
		return color.NRGBA{}, errors.New("nil source color")
	}
	// Straight-alpha values must not pass through Color.RGBA: that round trip
	// loses hidden RGB and can invent 16-bit rounding at partial alpha.
	var value color.NRGBA64
	switch c := c.(type) {
	case color.NRGBA:
		return c, nil
	case *color.NRGBA:
		return *c, nil
	case color.RGBA:
		return color.NRGBAModel.Convert(c).(color.NRGBA), nil
	case *color.RGBA:
		return color.NRGBAModel.Convert(*c).(color.NRGBA), nil
	case color.NRGBA64:
		value = c
	case *color.NRGBA64:
		value = *c
	default:
		value = color.NRGBA64Model.Convert(c).(color.NRGBA64)
	}
	if value.R%257 != 0 || value.G%257 != 0 || value.B%257 != 0 || value.A%257 != 0 {
		return color.NRGBA{}, errors.New("source needs exact 8-bit RGB and alpha")
	}
	return color.NRGBA{R: byte(value.R / 257), G: byte(value.G / 257), B: byte(value.B / 257), A: byte(value.A / 257)}, nil
}
func Key(c color.NRGBA) uint32 { return uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B) }
func Color(k uint32) color.NRGBA {
	return color.NRGBA{R: byte(k >> 16), G: byte(k >> 8), B: byte(k), A: 255}
}
func Grid(v byte, bits int) byte {
	step := 255 / ((1 << bits) - 1)
	lo := int(v) / step * step
	hi := min(255, lo+step)
	if int(v)-lo <= hi-int(v) {
		return byte(lo)
	}
	return byte(hi)
}
func Quantize(c color.NRGBA, bits int) color.NRGBA {
	return color.NRGBA{R: Grid(c.R, bits), G: Grid(c.G, bits), B: Grid(c.B, bits), A: 255}
}
func MaskPixel(mask *[]byte, at, total int, alpha byte) {
	if alpha < 128 && *mask == nil {
		*mask = make([]byte, total)
		for i := 0; i < at; i++ {
			(*mask)[i] = 1
		}
	}
	if *mask != nil && alpha >= 128 {
		(*mask)[at] = 1
	}
}
func Distance(r, g, b float64, c color.NRGBA) float64 {
	dr, dg, db := r-float64(c.R), g-float64(c.G), b-float64(c.B)
	red := 0.2126 * dr * dr
	green := 0.7152 * dg * dg
	blue := 0.0722 * db * db
	return (red + green) + blue
}
