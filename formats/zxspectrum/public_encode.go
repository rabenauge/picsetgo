package zxspectrum

import (
	"context"
	"errors"
	"image"
	"image/color"
	"io"
	"math"
	"sort"

	"github.com/rabenauge/picsetgo/internal/nativeexport"
	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

// EncodeOptions borrows native components until EncodeContext returns. Complete
// same-format components are preserved verbatim, EVEN WITH A STALE PREVIEW, just
// as the original low-level codec. An editor must first prove their provenance
// against committed pixels/palette; this API alone is not strict editor export.
type EncodeOptions struct {
	FormatID           string
	Bitmap, Attributes []byte
}

func nearestColor(c color.NRGBA, palette []color.NRGBA) int {
	best, distance := 0, math.Inf(1)
	for i, p := range palette {
		d := rasterconvert.Distance(float64(c.R), float64(c.G), float64(c.B), p)
		if d < distance {
			best, distance = i, d
		}
	}
	return best
}

// encodeScreen prepares a complete bounded payload before invoking a writer. The
// source is sampled one cell at a time, including straight-alpha hidden RGB.
func encodeScreen(ctx context.Context, s rasterconvert.Source, o EncodeOptions) ([]byte, error) {
	if s.Width != width || s.Height != height {
		return nil, errors.New("Spectrum output must be 256x192")
	}
	output := make([]byte, screenSize)
	if o.FormatID == FormatID && len(o.Bitmap) == bitmapSize && len(o.Attributes) == attributeSize {
		copy(output, o.Bitmap)
		copy(output[bitmapSize:], o.Attributes)
		return output, ctx.Err()
	}
	palette := CanonicalPalette()
	for cy := 0; cy < height/8; cy++ {
		for cx := 0; cx < width/8; cx++ {
			if e := ctx.Err(); e != nil {
				return nil, e
			}
			var counts [16]int
			var pixels [64]color.NRGBA
			for y := 0; y < 8; y++ {
				for x := 0; x < 8; x++ {
					c, e := s.Pixel(cx*8+x, cy*8+y)
					if e != nil {
						return nil, e
					}
					pixels[y*8+x] = c
					counts[nearestColor(c, palette)]++
				}
			}
			ranked := make([]int, 0, 16)
			for i, n := range counts {
				if n > 0 {
					ranked = append(ranked, i)
				}
			}
			sort.Slice(ranked, func(i, j int) bool {
				a, b := ranked[i], ranked[j]
				if counts[a] != counts[b] {
					return counts[a] > counts[b]
				}
				return a < b
			})
			first := ranked[0]
			bright := first >> 3
			paper, ink := -1, -1
			for _, code := range ranked {
				if code == 0 || code>>3 == bright {
					if paper < 0 {
						paper = code
					} else {
						ink = code
						break
					}
				}
			}
			if paper < 0 {
				paper = first
			}
			if ink < 0 {
				ink = paper
			}
			output[bitmapSize+cy*32+cx] = byte(bright<<6 | (paper&7)<<3 | (ink & 7))
			pair := [2]color.NRGBA{palette[paper], palette[ink]}
			for y := 0; y < 8; y++ {
				var bits byte
				for x := 0; x < 8; x++ {
					if nearestColor(pixels[y*8+x], pair[:]) == 1 {
						bits |= 0x80 >> x
					}
				}
				output[bitmapOffset(cy*8+y, cx)] = bits
			}
		}
	}
	return output, ctx.Err()
}

// EncodeContext writes exactly one SCR screen, reporting bytes accepted even if
// the writer fails. It cannot roll back a failing writer: callers use an atomic
// destination when required. No output is emitted for validation/cancel errors
// encountered while preparing the screen. Input buffers are never modified.
func EncodeContext(ctx context.Context, w io.Writer, img image.Image, o EncodeOptions) (int64, error) {
	if e := validateContext(ctx); e != nil {
		return 0, e
	}
	if nativeexport.NilWriter(w) {
		return 0, errors.New("zxspectrum: missing writer")
	}
	s, e := rasterconvert.New(ctx, img, 16<<20, 16384)
	if e != nil {
		return 0, e
	}
	payload, e := encodeScreen(ctx, s, o)
	if e != nil {
		return 0, e
	}
	if e = ctx.Err(); e != nil {
		return 0, e
	}
	n, e := w.Write(payload)
	if n < 0 || n > len(payload) {
		return 0, errors.New("zxspectrum: invalid writer byte count")
	}
	if e != nil {
		return int64(n), e
	}
	if n != len(payload) {
		return int64(n), io.ErrShortWrite
	}
	return int64(n), ctx.Err()
}
