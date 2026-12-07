// Package c64bitmap prepares native C64 bitmap color codes and component files.
// Exact validation/encoding never reduces colors. ConvertContext is explicit.
// Callers reserve working/result storage before these synchronous operations.
package c64bitmap

import (
	"context"
	"errors"
	"image/color"
	"math/bits"

	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

type SourceCode struct {
	SourceColor color.NRGBA
	ColorCode   uint8
	Pinned      bool
}
type Options struct {
	Mode        string
	Palette     []color.NRGBA
	Assignments []SourceCode
	Border      *uint8
}
type Raster struct {
	Width, Height int
	Mode          string
	Indices       []byte
	Palette       []color.NRGBA
	Background    uint8
	Border        *uint8
	packing       *packing
}

// Components owns its byte slices; changing them cannot change a prepared raster.
type Components struct {
	Bitmap, Screen, ColorRAM, Border []byte
	Background                       uint8
}
type packing struct {
	mode                string
	background          uint8
	bitmap, screen, ram []byte
}

func dimensions(mode string) (width, cellWidth, colors int, e error) {
	switch mode {
	case "hires-bitmap":
		return 320, 8, 2, nil
	case "multicolor-bitmap":
		return 160, 4, 4, nil
	}
	return 0, 0, 0, errors.New("c64 bitmap: unknown bitmap mode")
}
func invalid(message string) error { return errors.New("c64 bitmap: " + message) }
func checkedContext(ctx context.Context) error {
	if ctx == nil {
		return invalid("missing context")
	}
	return ctx.Err()
}
func cellError(cx, cy, cw int, message string) error {
	return nativeexport.Invalid("c64-cell-colors", message, cx*cw, cy*8, cw, 8)
}

func ValidateContext(ctx context.Context, r Raster) error {
	if e := checkedContext(ctx); e != nil {
		return e
	}
	w, cw, _, e := dimensions(r.Mode)
	if e != nil {
		return e
	}
	if r.Width != w || r.Height != 200 || len(r.Indices) != w*200 || len(r.Palette) != 16 || r.Background > 15 || r.Border != nil && *r.Border > 15 {
		return invalid("invalid dimensions, indices, palette or register")
	}
	for i, code := range r.Indices {
		if i&255 == 0 {
			if e = ctx.Err(); e != nil {
				return e
			}
		}
		if code > 15 {
			return invalid("native color code exceeds15")
		}
	}
	for cy := 0; cy < 25; cy++ {
		for cx := 0; cx < 40; cx++ {
			if e = ctx.Err(); e != nil {
				return e
			}
			var mask uint16
			for y := 0; y < 8; y++ {
				for x := 0; x < cw; x++ {
					mask |= 1 << r.Indices[(cy*8+y)*w+cx*cw+x]
				}
			}
			if r.Mode == "hires-bitmap" && bits.OnesCount16(mask) > 2 {
				return cellError(cx, cy, cw, "Hires cell has more than two native colors")
			}
			if r.Mode == "multicolor-bitmap" && bits.OnesCount16(mask&^(1<<r.Background)) > 3 {
				return cellError(cx, cy, cw, "chosen background leaves more than three local colors")
			}
		}
	}
	return ctx.Err()
}
