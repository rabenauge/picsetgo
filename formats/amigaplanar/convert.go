package amigaplanar

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"math/bits"
	"slices"

	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

// ConvertOptions explicitly permits reduction of RGB precision, palette size and
// alpha. Empty options select no dithering or resizing. Conversion never edits
// its source. An ordered exact target palette belongs to PrepareContext instead.
type ConvertOptions struct {
	Dither, Resize string
	Background     *color.NRGBA
}

type ConversionStep struct {
	Operation string `json:"operation"`
	Message   string `json:"message"`
}

// Conversion owns all raster slices. Steps describe the actual lossy operations.
// GeneratedBaseColors is nonzero for EHB and excludes repeated storage registers.
type Conversion struct {
	Raster              Raster
	Steps               []ConversionStep
	GeneratedBaseColors int
}

// ConversionBytes bounds owned output and conversion scratch, including a compact
// unique RGB list, RGB24 bitset, two diffusion rows, EHB frequencies and buckets.
// Integrators reserve this allowance before calling ConvertContext. Encoding and
// a caller-owned source image are separate reservations.
func ConversionBytes(width, height int) (int64, error) {
	if _, e := PreparationBytes(width, height); e != nil {
		return 0, e
	}
	return 6*int64(width)*int64(height) + 48*int64(width) + 3<<20, nil
}

func conversionError(e error) error {
	if errors.Is(e, context.Canceled) || errors.Is(e, context.DeadlineExceeded) || errors.Is(e, ErrInvalid) {
		return e
	}
	return invalid(e.Error())
}

func dimensionLimit(m Mode) int {
	if m.Hardware == "aga" {
		return 16384
	}
	return 4096
}

// ConvertContext implements the actual Amiga median-cut/component-grid/weighted
// mapping and EHB frequency selection. Unlike exact preparation this may change
// colors and alpha; callers must make that choice explicit to their users.
func ConvertContext(ctx context.Context, img image.Image, p Profile, options ConvertOptions) (Conversion, error) {
	s, e := rasterconvert.New(ctx, img, MaxPixels, 16384)
	if e != nil {
		return Conversion{}, conversionError(e)
	}
	m, e := ResolveProfile(p)
	if e != nil {
		return Conversion{}, e
	}
	if options.Dither == "" {
		options.Dither = "none"
	}
	if options.Resize == "" {
		options.Resize = "none"
	}
	switch options.Dither {
	case "none", "bayer2", "bayer4", "floyd-steinberg":
	default:
		return Conversion{}, invalid("unsupported dither")
	}
	switch options.Resize {
	case "none", "nearest", "crop", "pad":
	default:
		return Conversion{}, invalid("unsupported resize")
	}
	result := Conversion{Steps: make([]ConversionStep, 0, 5)}
	limit := dimensionLimit(m)
	resized := s.Width > limit || s.Height > limit
	if resized {
		if options.Resize == "none" {
			return Conversion{}, invalid("Image dimensions require an explicit resize option")
		}
		s.Width, s.Height = min(s.Width, limit), min(s.Height, limit)
		s.Nearest = options.Resize == "nearest"
		if options.Background != nil {
			s.Background = *options.Background
		}
		result.Steps = append(result.Steps, ConversionStep{"resize", fmt.Sprintf("%dx%d converted to %dx%d", s.Bounds.Dx(), s.Bounds.Dy(), s.Width, s.Height)})
	}
	var palette []color.NRGBA
	var mask []byte
	if m.ModeID == "ocs-ehb" {
		palette, mask, e = ehbPalette(ctx, s)
		if e == nil {
			result.GeneratedBaseColors = len(palette) / 2
			result.Steps = append(result.Steps, ConversionStep{"ehb-palette", fmt.Sprintf("Selected %d EHB bases and derived half-bright colors without dithering", result.GeneratedBaseColors)})
		}
		options.Dither = "none"
	} else {
		palette, mask, e = rasterconvert.MedianCut(ctx, s, m.MaxColors, !resized)
		if e == nil {
			changed := false
			quantized := make([]color.NRGBA, 0, len(palette))
			for _, c := range palette {
				q := rasterconvert.Quantize(c, m.ComponentBits)
				changed = changed || c != q
				if !slices.Contains(quantized, q) {
					quantized = append(quantized, q)
				}
			}
			palette = quantized
			if changed {
				result.Steps = append(result.Steps, ConversionStep{"hardware-quantize", "Quantized colors to the target RGB component grid without dithering"})
			}
			result.Steps = append(result.Steps, ConversionStep{"palette", fmt.Sprintf("Reduced to %d colors", len(palette))})
			if options.Dither != "none" {
				result.Steps = append(result.Steps, ConversionStep{"dither", "Applied " + options.Dither})
			}
		}
	}
	if e != nil {
		return Conversion{}, conversionError(e)
	}
	indices, e := rasterconvert.Map(ctx, s, palette, options.Dither)
	if e != nil {
		return Conversion{}, conversionError(e)
	}
	r := Raster{Width: s.Width, Height: s.Height, Palette: palette, Indices: indices, Mask: mask}
	if m.ModeID == "ocs-ehb" {
		r.Planes, r.CAMG = 6, 0x80
		k := result.GeneratedBaseColors
		if k < 32 {
			// Only generated registers are normalized. Preserve the original visual
			// result while making indices match the hardware's fixed half slots.
			base := make([]color.NRGBA, 32)
			for i := range base {
				base[i] = palette[0]
			}
			copy(base, palette[:k])
			r.Palette = halfbrite(base)
			for i, n := range r.Indices {
				if int(n) >= k {
					r.Indices[i] = byte(32 + int(n) - k)
				}
			}
			result.Steps = append(result.Steps, ConversionStep{"ehb-registers", "Repeated generated base colors to fill 32 EHB registers and remapped half-bright indices without changing converted pixels"})
		}
	} else {
		r.Planes = max(1, bits.Len(uint(max(2, len(palette))-1)))
	}
	if e = ctx.Err(); e != nil {
		return Conversion{}, e
	}
	if _, e = Validate(r, m.Profile); e != nil {
		return Conversion{}, e
	}
	result.Raster = r
	return result, nil
}

func halfbrite(base []color.NRGBA) []color.NRGBA {
	palette := make([]color.NRGBA, len(base)*2)
	copy(palette, base)
	for i, c := range base {
		palette[len(base)+i] = color.NRGBA{R: c.R >> 1, G: c.G >> 1, B: c.B >> 1, A: 255}
	}
	return palette
}

func ehbPalette(ctx context.Context, s rasterconvert.Source) ([]color.NRGBA, []byte, error) {
	// Fixed RGB4 counts plus insertion order retain the reference summation
	// order without a pixel-sized map. At most 4096 candidates are ranked.
	var counts [4096]int
	order := make([]uint16, 0, 4096)
	var mask []byte
	for y := 0; y < s.Height; y++ {
		if e := ctx.Err(); e != nil {
			return nil, nil, e
		}
		for x := 0; x < s.Width; x++ {
			c, e := s.Pixel(x, y)
			if e != nil {
				return nil, nil, e
			}
			rasterconvert.MaskPixel(&mask, y*s.Width+x, s.Width*s.Height, c.A)
			if c.A < 128 {
				continue
			}
			c = rasterconvert.Quantize(c, 4)
			key := uint16(c.R/17)<<8 | uint16(c.G/17)<<4 | uint16(c.B/17)
			if counts[key] == 0 {
				order = append(order, key)
			}
			counts[key]++
		}
	}
	decode := func(k uint16) color.NRGBA {
		return color.NRGBA{R: byte(k>>8) * 17, G: byte(k>>4&15) * 17, B: byte(k&15) * 17, A: 255}
	}
	type candidate struct {
		key   uint16
		error float64
	}
	ranked := make([]candidate, len(order))
	for i, k := range order {
		if e := ctx.Err(); e != nil {
			return nil, nil, e
		}
		c := decode(k)
		half := color.NRGBA{R: c.R >> 1, G: c.G >> 1, B: c.B >> 1, A: 255}
		var sum float64
		for _, source := range order {
			v := decode(source)
			d := math.Min(rasterconvert.Distance(float64(v.R), float64(v.G), float64(v.B), c), rasterconvert.Distance(float64(v.R), float64(v.G), float64(v.B), half))
			sum += float64(counts[source]) * d
		}
		ranked[i] = candidate{k, sum}
	}
	slices.SortFunc(ranked, func(a, b candidate) int {
		if a.error < b.error {
			return -1
		}
		if a.error > b.error {
			return 1
		}
		return int(a.key) - int(b.key)
	})
	base := make([]color.NRGBA, min(32, len(ranked)))
	for i := range base {
		base[i] = decode(ranked[i].key)
	}
	if len(base) == 0 {
		base = []color.NRGBA{{A: 255}}
	}
	return halfbrite(base), mask, ctx.Err()
}
