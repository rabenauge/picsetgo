package c64bitmap

import (
	"context"
	"image"
	"math"
	"math/bits"
	"slices"
	"strings"

	"github.com/rabenauge/picsetgo/formats/c64raw"
	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

// ConvertContext maps source RGB (including hidden RGB) and explicit assignments
// to native codes, then applies the actual pinned/frequency cell optimization.
// Like the Original fixed-size native converter it ignores source alpha. The
// application must perform any requested background compositing before this call.
func ConvertContext(ctx context.Context, img image.Image, o Options) (Raster, error) {
	if e := checkedContext(ctx); e != nil {
		return Raster{}, e
	}
	w, _, _, e := dimensions(o.Mode)
	if e != nil {
		return Raster{}, e
	}
	s, e := rasterconvert.New(ctx, img, 64000, 320)
	if e != nil {
		return Raster{}, e
	}
	if s.Bounds.Empty() || s.Width != w || s.Height != 200 {
		return Raster{}, invalid("fixed bitmap dimensions require an explicit source transform")
	}
	if len(o.Assignments) > 65536 || o.Border != nil && *o.Border > 15 {
		return Raster{}, invalid("invalid assignments or border register")
	}
	if o.Palette != nil && len(o.Palette) != 16 {
		return Raster{}, invalid("display palette needs16 colors")
	}
	pal := slices.Clone(o.Palette)
	if pal == nil {
		pal = c64raw.DefaultPalette()
	}
	assignments := make(map[uint32]SourceCode, len(o.Assignments))
	for i, a := range o.Assignments {
		if i&255 == 0 {
			if e = ctx.Err(); e != nil {
				return Raster{}, e
			}
		}
		key := rasterconvert.Key(a.SourceColor)
		if _, exists := assignments[key]; exists || a.ColorCode > 15 {
			return Raster{}, invalid("duplicate RGB assignment or invalid native color code")
		}
		assignments[key] = a
	}
	indices, pins := make([]byte, w*200), make([]byte, w*200)
	for i := range pins {
		pins[i] = 255
	}
	cache := make(map[uint32]SourceCode, min(w*200, 256))
	var labs [16]lab
	for i, c := range pal {
		labs[i] = colorLab(c)
	}
	for y := 0; y < 200; y++ {
		for x := 0; x < w; x++ {
			at := y*w + x
			if at&255 == 0 {
				if e = ctx.Err(); e != nil {
					return Raster{}, e
				}
			}
			c, err := s.Pixel(x, y)
			if err != nil {
				return Raster{}, err
			}
			key := rasterconvert.Key(c)
			a, ok := cache[key]
			if !ok {
				a, ok = assignments[key]
				if !ok {
					v := colorLab(c)
					best := math.Inf(1)
					for code, target := range labs {
						next := labDistance(v, target)
						if next < best {
							best = next
							a.ColorCode = uint8(code)
						}
					}
				}
				cache[key] = a
			}
			indices[at] = a.ColorCode
			if a.Pinned {
				pins[at] = a.ColorCode
			}
		}
	}
	r := Raster{Width: w, Height: 200, Mode: strings.Clone(o.Mode), Indices: indices, Palette: pal}
	if o.Border != nil {
		v := *o.Border
		r.Border = &v
	}
	if r.Mode == "multicolor-bitmap" {
		r.Background, e = chooseBackground(ctx, indices, pins)
		if e != nil {
			return Raster{}, e
		}
	}
	p, converted, e := pack(ctx, r, pins)
	if e != nil {
		return Raster{}, e
	}
	r.Indices = converted
	r.packing = p
	return r, ctx.Err()
}

func chooseBackground(ctx context.Context, indices, pins []byte) (byte, error) {
	var counts [16]int
	var masks [1000]uint16
	for y := 0; y < 200; y++ {
		if e := ctx.Err(); e != nil {
			return 0, e
		}
		for x := 0; x < 160; x++ {
			at := y*160 + x
			counts[indices[at]]++
			if pins[at] != 255 {
				masks[(y/8)*40+x/4] |= 1 << indices[at]
			}
		}
	}
	order, n := rank(counts, true)
	for _, background := range order[:n] {
		valid := true
		for _, mask := range masks {
			if bits.OnesCount16(mask&^(1<<background)) > 3 {
				valid = false
				break
			}
		}
		if valid {
			return background, nil
		}
	}
	for cell, mask := range masks {
		if bits.OnesCount16(mask) >= 4 {
			return 0, cellError(cell%40, cell/40, 4, "incompatible pinned native colors: no shared background can satisfy this cell")
		}
	}
	return 0, invalid("shared background cannot satisfy pinned native colors")
}
