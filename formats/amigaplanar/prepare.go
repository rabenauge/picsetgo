package amigaplanar

import (
	"context"
	"image"
	"image/color"
	"reflect"
	"slices"

	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

// PreparationBytes validates geometry and conservatively estimates owned index,
// mask, palette and lookup scratch. An integrating application reserves this
// allowance before calling PrepareContext; no application memory pool is owned here.
func PreparationBytes(width, height int) (int64, error) {
	if width < 1 || height < 1 || width > 16384 || height > 16384 || int64(width)*int64(height) > MaxPixels {
		return 0, invalid("invalid preparation geometry")
	}
	return int64(width)*int64(height)*2 + 64<<10, nil
}

// PrepareContext creates owned explicit indices/mask from exact 8-bit pixels.
// An ordered palette is never deduplicated. A paletted image without an explicit
// target preserves its semantic indices; RGB input cannot invent those roles.
// Empty targets collect exact colors except EHB, which requires known base registers.
func PrepareContext(ctx context.Context, img image.Image, palette []color.NRGBA, p Profile, planes int) (Raster, error) {
	if ctx == nil || img == nil || (reflect.ValueOf(img).Kind() == reflect.Pointer && reflect.ValueOf(img).IsNil()) {
		return Raster{}, invalid("preparation needs context and image")
	}
	if e := ctx.Err(); e != nil {
		return Raster{}, e
	}
	m, e := ResolveProfile(p)
	if e != nil {
		return Raster{}, e
	}
	b := img.Bounds()
	if _, e = PreparationBytes(b.Dx(), b.Dy()); e != nil {
		return Raster{}, e
	}
	explicit := palette != nil
	if len(palette) > 256 {
		return Raster{}, invalid("target palette exceeds 256 registers")
	}
	preserved, paletted := img.(*image.Paletted)
	keep := paletted && !explicit
	r := Raster{Width: b.Dx(), Height: b.Dy(), Planes: planes, Palette: slices.Clone(palette)}
	if keep {
		if len(preserved.Palette) == 0 || len(preserved.Palette) > 256 {
			return Raster{}, invalid("invalid source palette")
		}
		r.Palette = make([]color.NRGBA, len(preserved.Palette))
		for i, c := range preserved.Palette {
			v, err := storedPaletteColor(c)
			if err != nil {
				return Raster{}, err
			}
			v.A = 255
			r.Palette[i] = v
		}
	}
	if m.ModeID == "ocs-ehb" && len(r.Palette) == 0 {
		return Raster{}, invalid("EHB needs an ordered base palette")
	}
	// Before allocating full arrays, validate palette, depth and all small targets
	// against a one-pixel representative. Real indices are validated after mapping.
	if len(r.Palette) > 0 {
		small := Raster{Width: 1, Height: 1, Indices: []byte{0}, Palette: r.Palette, Planes: planes}
		if _, e = Validate(small, p); e != nil {
			return Raster{}, e
		}
	}
	lookup := make(map[color.NRGBA]byte, 256)
	add := func(c color.NRGBA, index byte) {
		c.A = 255
		if _, ok := lookup[c]; !ok {
			lookup[c] = index
		}
	}
	for i, c := range r.Palette {
		add(c, byte(i))
	}
	if m.ModeID == "ocs-ehb" && len(r.Palette) < 64 {
		for i, c := range r.Palette {
			add(color.NRGBA{R: c.R >> 1, G: c.G >> 1, B: c.B >> 1, A: 255}, byte(32+i))
		}
	}
	r.Indices = make([]byte, r.Width*r.Height)
	r.Mask = make([]byte, len(r.Indices))
	grid := byte(255 / ((1 << m.ComponentBits) - 1))
	for y := 0; y < r.Height; y++ {
		if e = ctx.Err(); e != nil {
			return Raster{}, e
		}
		for x := 0; x < r.Width; x++ {
			index := y*r.Width + x
			if paletted && int(preserved.ColorIndexAt(b.Min.X+x, b.Min.Y+y)) >= len(preserved.Palette) {
				return Raster{}, invalid("source pixel has no palette register")
			}
			c, exact := nativeexport.Color8(img.At(b.Min.X+x, b.Min.Y+y))
			if !exact {
				return Raster{}, invalid("pixels need exact 8-bit color and binary alpha")
			}
			if c.A != 0 {
				r.Mask[index] = 255
			}
			if keep {
				r.Indices[index] = preserved.ColorIndexAt(b.Min.X+x, b.Min.Y+y)
				continue
			}
			if c.A == 0 {
				continue
			}
			c.A = 255
			if n, ok := lookup[c]; ok {
				if m.ModeID == "ocs-ehb" && len(r.Palette) < 32 && shortEHBColor(r.Palette, n) != c {
					return Raster{}, invalid("short EHB target changes half-bright pixels; provide all 32 ordered base registers")
				}
				r.Indices[index] = n
				continue
			}
			if explicit || m.ModeID == "ocs-ehb" {
				return Raster{}, invalid("pixel is outside ordered target palette")
			}
			if len(r.Palette) >= m.StoredColors || c.R%grid != 0 || c.G%grid != 0 || c.B%grid != 0 {
				return Raster{}, invalid("pixel exceeds hardware palette/precision")
			}
			n := byte(len(r.Palette))
			r.Palette = append(r.Palette, c)
			lookup[c] = n
			r.Indices[index] = n
		}
	}
	if len(r.Palette) == 0 {
		r.Palette = []color.NRGBA{{A: 255}}
	}
	if _, e = Validate(r, p); e != nil {
		return Raster{}, e
	}
	if e = ctx.Err(); e != nil {
		return Raster{}, e
	}
	return r, nil
}

// Stored RGB is independent of palette alpha: an unused/transparent register must
// not lose its RGB value, while visible pixel alpha is still checked separately.
func storedPaletteColor(c color.Color) (color.NRGBA, error) {
	if c == nil || (reflect.ValueOf(c).Kind() == reflect.Pointer && reflect.ValueOf(c).IsNil()) {
		return color.NRGBA{}, invalid("nil palette register")
	}
	var v color.NRGBA64
	switch c := c.(type) {
	case color.NRGBA:
		c.A = 255
		return c, nil
	case *color.NRGBA:
		value := *c
		value.A = 255
		return value, nil
	case color.NRGBA64:
		v = c
	case *color.NRGBA64:
		v = *c
	default:
		v = color.NRGBA64Model.Convert(c).(color.NRGBA64)
	}
	if v.R%257 != 0 || v.G%257 != 0 || v.B%257 != 0 {
		return color.NRGBA{}, invalid("palette RGB needs exact 8-bit components")
	}
	return color.NRGBA{R: byte(v.R / 257), G: byte(v.G / 257), B: byte(v.B / 257), A: 255}, nil
}

// The actual exchange decoder concatenates halves after the available bases.
// Explicit indexed encoders may preserve those known source bytes; convenience
// preparation must not claim a different RGBA pixel is represented exactly.
func shortEHBColor(palette []color.NRGBA, index byte) color.NRGBA {
	n, base := int(index), len(palette)
	c := color.NRGBA{A: 255}
	if n < base {
		c = palette[n]
	} else if n < base*2 {
		b := palette[n-base]
		c = color.NRGBA{R: b.R >> 1, G: b.G >> 1, B: b.B >> 1, A: 255}
	}
	c.A = 255
	return c
}
