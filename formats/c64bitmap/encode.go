package c64bitmap

import (
	"context"
	"image/color"
	"io"
	"math"
	"slices"

	"github.com/rabenauge/picsetgo/internal/nativeexport"
	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

func pack(ctx context.Context, r Raster, pins []byte) (*packing, []byte, error) {
	_, cw, maxColors, _ := dimensions(r.Mode)
	p := &packing{mode: r.Mode, background: r.Background, bitmap: make([]byte, 8000), screen: make([]byte, 1000)}
	if r.Mode == "multicolor-bitmap" {
		p.ram = make([]byte, 1000)
	}
	converted := make([]byte, len(r.Indices))
	for cy := 0; cy < 25; cy++ {
		for cx := 0; cx < 40; cx++ {
			if e := ctx.Err(); e != nil {
				return nil, nil, e
			}
			var counts [16]int
			var pinned [16]bool
			for y := 0; y < 8; y++ {
				for x := 0; x < cw; x++ {
					at := (cy*8+y)*r.Width + cx*cw + x
					code := r.Indices[at]
					counts[code]++
					if pins != nil && pins[at] != 255 {
						pinned[code] = true
					}
				}
			}
			var selected [4]byte
			n := 0
			if r.Mode == "multicolor-bitmap" {
				selected[0] = r.Background
				n = 1
				pinned[r.Background] = false
			}
			for code, keep := range pinned {
				if keep {
					if n == maxColors {
						return nil, nil, cellError(cx, cy, cw, "incompatible pinned native colors exceed this cell's capacity")
					}
					selected[n] = byte(code)
					n++
				}
			}
			order, count := rank(counts, false)
			for _, code := range order[:count] {
				if n == maxColors {
					break
				}
				if slices.Contains(selected[:n], code) {
					continue
				}
				selected[n] = code
				n++
			}
			for n < maxColors {
				selected[n] = selected[max(0, n-1)]
				n++
			}
			cell := cy*40 + cx
			if r.Mode == "hires-bitmap" {
				p.screen[cell] = selected[1]<<4 | selected[0]
			} else {
				p.screen[cell] = selected[1]<<4 | selected[2]
				p.ram[cell] = selected[3]
			}
			for y := 0; y < 8; y++ {
				var packed byte
				for x := 0; x < cw; x++ {
					at := (cy*8+y)*r.Width + cx*cw + x
					wanted := r.Indices[at]
					slot := slices.Index(selected[:maxColors], wanted)
					if slot < 0 {
						c := r.Palette[wanted]
						slot = nearest(c, r.Palette, selected[:maxColors])
					}
					converted[at] = selected[slot]
					if r.Mode == "hires-bitmap" {
						if slot == 1 {
							packed |= 0x80 >> x
						}
					} else {
						packed |= byte(slot) << (6 - x*2)
					}
				}
				p.bitmap[cell*8+y] = packed
			}
		}
	}
	return p, converted, nil
}
func nearest(c color.NRGBA, pal []color.NRGBA, codes []byte) int {
	best, slot := math.Inf(1), 0
	for i, code := range codes {
		d := rasterconvert.Distance(float64(c.R), float64(c.G), float64(c.B), pal[code])
		if d < best {
			best, slot = d, i
		}
	}
	return slot
}
func matchesPacking(ctx context.Context, r Raster, p *packing) (bool, error) {
	if p == nil || p.mode != r.Mode || p.background != r.Background {
		return false, nil
	}
	_, cw, _, _ := dimensions(r.Mode)
	for cy := 0; cy < 25; cy++ {
		for cx := 0; cx < 40; cx++ {
			if e := ctx.Err(); e != nil {
				return false, e
			}
			cell := cy*40 + cx
			screen := p.screen[cell]
			colors := [4]byte{screen & 15, screen >> 4}
			if r.Mode == "multicolor-bitmap" {
				colors = [4]byte{r.Background, screen >> 4, screen & 15, p.ram[cell]}
			}
			for y := 0; y < 8; y++ {
				packed := p.bitmap[cell*8+y]
				for x := 0; x < cw; x++ {
					slot := int((packed >> (7 - x)) & 1)
					if r.Mode == "multicolor-bitmap" {
						slot = int((packed >> (6 - x*2)) & 3)
					}
					if colors[slot] != r.Indices[(cy*8+y)*r.Width+cx*cw+x] {
						return false, nil
					}
				}
			}
		}
	}
	return true, nil
}

func ComponentsContext(ctx context.Context, r Raster) (Components, error) {
	if e := ValidateContext(ctx, r); e != nil {
		return Components{}, e
	}
	match, e := matchesPacking(ctx, r, r.packing)
	if e != nil {
		return Components{}, e
	}
	p := r.packing
	if !match {
		p, _, e = pack(ctx, r, nil)
		if e != nil {
			return Components{}, e
		}
	}
	result := Components{Bitmap: slices.Clone(p.bitmap), Screen: slices.Clone(p.screen), ColorRAM: slices.Clone(p.ram), Background: r.Background}
	if r.Border != nil {
		result.Border = []byte{*r.Border}
	}
	return result, ctx.Err()
}

// EncodeContext validates the current public indices before writing. Preserving
// prepared cell packing prevents a second lossy Koala background selection; the
// private packing is reused only while it still describes those exact indices.
func EncodeContext(ctx context.Context, w io.Writer, r Raster, format string) error {
	if e := checkedContext(ctx); e != nil {
		return e
	}
	if w == nil {
		return invalid("missing writer")
	}
	if nativeexport.NilWriter(w) {
		return invalid("nil writer")
	}
	switch format {
	case "c64.koala":
		if r.Mode != "multicolor-bitmap" {
			return invalid("Koala requires Multicolor mode")
		}
	case "c64.art-studio", "c64.doodle":
		if r.Mode != "hires-bitmap" {
			return invalid("Hires output requires Hires mode")
		}
	case "c64.raw":
	default:
		return invalid("unsupported bitmap output format")
	}
	c, e := ComponentsContext(ctx, r)
	if e != nil {
		return e
	}
	var data []byte
	switch format {
	case "c64.koala":
		data = make([]byte, 10003)
		data[1] = 0x60
		copy(data[2:8002], c.Bitmap)
		copy(data[8002:9002], c.Screen)
		copy(data[9002:10002], c.ColorRAM)
		data[10002] = c.Background
	case "c64.art-studio":
		data = make([]byte, 9009)
		data[1] = 0x20
		copy(data[2:8002], c.Bitmap)
		copy(data[8002:9002], c.Screen)
	case "c64.doodle":
		data = make([]byte, 9218)
		data[1] = 0x5c
		copy(data[2:1002], c.Screen)
		copy(data[1026:9026], c.Bitmap)
	case "c64.raw":
		data = c.Bitmap
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if err := nativeexport.Write(w, data); err != nil {
		return err
	}
	return ctx.Err()
}
