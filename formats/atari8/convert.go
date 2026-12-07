package atari8

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"

	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

type ConvertOptions struct {
	Resize     string       `json:"resize,omitempty"`
	Dither     string       `json:"dither,omitempty"`
	Background *color.NRGBA `json:"background,omitempty"`
}
type Step struct {
	Operation string `json:"operation"`
	Message   string `json:"message"`
}
type Conversion struct {
	Document *Decoded
	Steps    []Step
}

// ConversionBytes includes target samples, output, transient packing and bounded
// metadata. Source pixels are borrowed synchronously, never cloned or retained.
func ConversionBytes(w, h int, target Target) (int64, error) {
	if w < 1 || h < 1 || w > 16384 || h > 16384 || int64(w)*int64(h) > 16<<20 {
		return 0, errors.New("atari8: invalid or oversized source geometry")
	}
	_, m, e := normalizeTarget(target)
	if e != nil {
		return 0, e
	}
	if m.Storage == "text" {
		return 0, errors.New("atari8: automatic RGBA-to-charset generation is unavailable; supply native screen and charset components")
	}
	return int64(m.Width*m.Height)*16 + (256 << 10), nil
}

func ConvertContext(ctx context.Context, img image.Image, target Target, o ConvertOptions) (Conversion, error) {
	if e := validContext(ctx); e != nil {
		return Conversion{}, e
	}
	t, m, e := normalizeTarget(target)
	if e != nil {
		return Conversion{}, e
	}
	s, e := rasterconvert.New(ctx, img, 16<<20, 16384)
	if e != nil {
		return Conversion{}, e
	}
	if _, e = ConversionBytes(s.Width, s.Height, t); e != nil {
		return Conversion{}, e
	}
	switch o.Resize {
	case "", "none", "nearest", "crop", "pad":
	default:
		return Conversion{}, errors.New("atari8: unsupported resize option")
	}
	// The actual Atari8 converter accepts these names but quantizes without
	// dithering, unlike several other native converters.
	switch o.Dither {
	case "", "none", "bayer2", "bayer4", "floyd-steinberg":
	default:
		return Conversion{}, errors.New("atari8: unsupported dither option")
	}
	steps := make([]Step, 0, 4)
	if s.Width != m.Width || s.Height != m.Height {
		if o.Resize == "" || o.Resize == "none" {
			return Conversion{}, errors.New("atari8: image dimensions require an explicit resize option")
		}
		steps = append(steps, Step{"resize", fmt.Sprintf("%dx%d converted to %dx%d", s.Width, s.Height, m.Width, m.Height)})
		s.Nearest = o.Resize == "nearest"
	}
	s.Width, s.Height = m.Width, m.Height
	if o.Background != nil {
		s.Background = *o.Background
	}
	// Sampling only the bounded target also fixes each input color once for the
	// repeated derived-register search, preserving row-major floating-point sums.
	samples := make([]color.NRGBA, m.Width*m.Height)
	for y := 0; y < m.Height; y++ {
		if e = ctx.Err(); e != nil {
			return Conversion{}, e
		}
		for x := 0; x < m.Width; x++ {
			c, err := s.Pixel(x, y)
			if err != nil {
				return Conversion{}, err
			}
			samples[y*m.Width+x] = c
		}
	}
	palette := CanonicalPalette(t.Profile.VideoStandard)
	registers, candidates, e := conversionRegisters(ctx, samples, palette, m)
	if e != nil {
		return Conversion{}, e
	}
	d := &Decoded{Header: Header{FormatID: t.FormatID, ModeID: m.ID, Kind: "raster", Width: m.Width, Height: m.Height, AspectX: m.AspectX, AspectY: m.AspectY}, Palette: palette, Profile: *t.Profile, Native: Native{Registers: registers}, Indices: make([]byte, len(samples)), Pixels: image.NewNRGBA(image.Rect(0, 0, m.Width, m.Height))}
	for y := 0; y < m.Height; y++ {
		if e = ctx.Err(); e != nil {
			return Conversion{}, e
		}
		for x := 0; x < m.Width; x++ {
			i := y*m.Width + x
			code, _ := nearestCode(samples[i], palette, candidates)
			d.Indices[i] = code
			c := palette[code]
			copy(d.Pixels.Pix[i*4:i*4+4], []byte{c.R, c.G, c.B, c.A})
		}
	}
	packed, e := encodeNative(ctx, d, EncodeOptions{})
	if e != nil {
		return Conversion{}, e
	}
	standard := standardLabel(t.Profile)
	steps = append(steps, Step{"hardware-quantize", fmt.Sprintf("Quantized source colors to the %s GTIA color-code grid without dithering", standard)}, Step{"gtia-registers", fmt.Sprintf("Mapped colors to native %s GTIA register codes", standard)})
	if t.FormatID == "atari8.raw" {
		d.Native.Bitmap = packed
		d.PayloadBytes = int64(len(samples)*5+len(palette)*4+len(registers)+len(packed)) + (64 << 10)
	} else {
		d, e = DecodeContext(ctx, packed, Options{FormatID: t.FormatID, Profile: t.Profile})
		if e != nil {
			return Conversion{}, e
		}
		if d.Native.Stored == nil {
			d.Native.Stored = packed
			d.PayloadBytes += int64(len(packed))
		}
		f, _ := findFormat(t.FormatID)
		step := Step{"atari8-layout", fmt.Sprintf("Packed %s native memory layout", f.Label)}
		if t.FormatID == "atari8.pic" {
			step = Step{"atari8-pic", "Packed Micro Illustrator PIC wrapper"}
		}
		steps = append(steps, step)
	}
	if e = ctx.Err(); e != nil {
		return Conversion{}, e
	}
	return Conversion{Document: d, Steps: steps}, nil
}

// Explicit conversions prevent fused multiply-add from changing JavaScript's
// operation boundaries or the first-candidate tie rule.
func colorError(a, b color.NRGBA) float64 {
	dr, dg, db := float64(a.R)-float64(b.R), float64(a.G)-float64(b.G), float64(a.B)-float64(b.B)
	r := float64(float64(0.2126*dr) * dr)
	g := float64(float64(0.7152*dg) * dg)
	bl := float64(float64(0.0722*db) * db)
	return float64(float64(r+g) + bl)
}
func nearestCode(c color.NRGBA, palette []color.NRGBA, candidates []byte) (byte, float64) {
	best, distance := byte(0), math.Inf(1)
	if candidates == nil {
		for code, p := range palette {
			d := colorError(c, p)
			if d < distance {
				best, distance = byte(code), d
			}
		}
	} else {
		for _, code := range candidates {
			d := colorError(c, palette[code])
			if d < distance {
				best, distance = code, d
			}
		}
	}
	return best, distance
}
func conversionRegisters(ctx context.Context, samples, palette []color.NRGBA, m Mode) ([]byte, []byte, error) {
	if m.ID == "gtia-9" || m.ID == "gtia-11" {
		bestRegister, bestError := byte(0), math.Inf(1)
		candidates := make([]byte, 16)
		for reg := 0; reg < 16; reg++ {
			for v := 0; v < 16; v++ {
				candidates[v] = byte(reg<<4 | v)
				if m.ID == "gtia-11" {
					candidates[v] = byte(v<<4 | reg)
				}
			}
			var total float64
			for i, c := range samples {
				if i%m.Width == 0 {
					if e := ctx.Err(); e != nil {
						return nil, nil, e
					}
				}
				_, err := nearestCode(c, palette, candidates)
				total += err
			}
			if total < bestError {
				bestRegister, bestError = byte(reg), total
			}
		}
		for v := 0; v < 16; v++ {
			candidates[v] = bestRegister<<4 | byte(v)
			if m.ID == "gtia-11" {
				candidates[v] = byte(v<<4) | bestRegister
			}
		}
		if m.ID == "gtia-9" {
			bestRegister <<= 4
		}
		return []byte{bestRegister}, candidates, nil
	}
	var counts [256]int
	for i, c := range samples {
		if i%m.Width == 0 {
			if e := ctx.Err(); e != nil {
				return nil, nil, e
			}
		}
		code, _ := nearestCode(c, palette, nil)
		counts[code]++
	}
	available := make([]byte, 0, 256)
	for code, n := range counts {
		if n != 0 {
			available = append(available, byte(code))
		}
	}
	sort.Slice(available, func(i, j int) bool {
		a, b := available[i], available[j]
		return counts[a] > counts[b] || counts[a] == counts[b] && a < b
	})
	registers := append([]byte(nil), available[:min(m.RegisterCount, len(available))]...)
	var selected [256]bool
	for _, code := range registers {
		selected[code] = true
	}
	for code := 0; len(registers) < m.RegisterCount; code++ {
		if !selected[code] {
			registers = append(registers, byte(code))
		}
	}
	return registers, registers, ctx.Err()
}
