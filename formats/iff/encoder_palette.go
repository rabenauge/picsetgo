package iff

import (
	"image"
	"image/color"
	"math/bits"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

type exportRaster struct {
	width, height, planes int
	palette               []color.NRGBA
	indices, alpha        []byte
	hasMask               bool
}

func exportPalette(src image.Image, limit int, aga bool) ([]color.NRGBA, bool) {
	p, ok := src.(*image.Paletted)
	if !ok || len(p.Palette) == 0 || len(p.Palette) > limit {
		return nil, false
	}
	palette := make([]color.NRGBA, len(p.Palette))
	for i, c := range p.Palette {
		rgb, exact := nativeexport.Color8(c)
		if !exact || (!aga && (rgb.R%17 != 0 || rgb.G%17 != 0 || rgb.B%17 != 0)) {
			return nil, false
		}
		rgb.A = 255 // transparency is represented by the separate mask plane
		palette[i] = rgb
	}
	return palette, true
}

func prepareExportRaster(img *picsetgo.Image, limit int, aga bool) (*exportRaster, error) {
	b := img.Bounds()
	r := &exportRaster{width: b.Dx(), height: b.Dy(), indices: make([]byte, b.Dx()*b.Dy()), alpha: make([]byte, b.Dx()*b.Dy())}
	palette, preserve := exportPalette(img.Image, limit, aga)
	r.palette = palette
	lookup := make(map[color.NRGBA]byte)
	maxIndex := 0
	for y := 0; y < r.height; y++ {
		for x := 0; x < r.width; x++ {
			px, py := b.Min.X+x, b.Min.Y+y
			if p, ok := img.Image.(*image.Paletted); ok && int(p.ColorIndexAt(px, py)) >= len(p.Palette) {
				return nil, nativeexport.Invalid("palette-index", "pixel references a missing palette entry", x, y, 1, 1)
			}
			c, exact := nativeexport.Color8(img.At(px, py))
			if !exact {
				return nil, nativeexport.Invalid("color-precision", "ILBM requires exact 8-bit colors and binary alpha", x, y, 1, 1)
			}
			pos := y*r.width + x
			if c.A == 0 {
				r.hasMask = true
				continue
			}
			if !aga && (c.R%17 != 0 || c.G%17 != 0 || c.B%17 != 0) {
				return nil, nativeexport.Invalid("amiga-color-grid", "OCS/ECS RGB components must be multiples of 17", x, y, 1, 1)
			}
			r.alpha[pos] = 255
			if preserve {
				index := img.Image.(*image.Paletted).ColorIndexAt(px, py)
				r.indices[pos] = index
				maxIndex = max(maxIndex, int(index))
				continue
			}
			index, found := lookup[c]
			if !found {
				if len(r.palette) >= limit {
					return nil, nativeexport.Invalid("amiga-palette-size", "image exceeds the selected hardware palette capacity", x, y, 1, 1)
				}
				index = byte(len(r.palette))
				lookup[c] = index
				r.palette = append(r.palette, c)
			}
			r.indices[pos] = index
		}
	}
	if preserve {
		r.palette = r.palette[:maxIndex+1]
	}
	if len(r.palette) == 0 {
		r.palette = []color.NRGBA{{A: 255}}
	}
	r.planes = max(1, bits.Len(uint(len(r.palette)-1)))
	for len(r.palette) < 1<<r.planes {
		r.palette = append(r.palette, color.NRGBA{A: 255})
	}
	return r, nil
}
