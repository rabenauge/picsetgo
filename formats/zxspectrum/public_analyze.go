package zxspectrum

import (
	"context"
	"errors"
	"fmt"
	"image"

	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

type Target struct {
	FormatID string   `json:"formatId,omitempty"`
	ModeID   string   `json:"modeId,omitempty"`
	Profile  *Profile `json:"displayProfile,omitempty"`
}
type Issue struct {
	Severity string         `json:"severity"`
	Code     string         `json:"code"`
	Message  string         `json:"message"`
	Rule     string         `json:"rule"`
	Details  map[string]any `json:"details,omitempty"`
}
type Analysis struct {
	Valid  bool    `json:"valid"`
	Issues []Issue `json:"issues"`
}

func validateTarget(t Target) error {
	if t.FormatID != "" && t.FormatID != FormatID {
		return errors.New("zxspectrum: unsupported target format")
	}
	if t.ModeID != "" && t.ModeID != ModeID {
		return errors.New("zxspectrum: unsupported target mode")
	}
	return validateProfile(t.Profile)
}

// AnalysisBytes bounds a complete RGB24 seen-bitset, at most768 cell issues,
// their detail maps/messages and the fixed palette. Source pixels stay borrowed.
func AnalysisBytes() int64 { return (2 << 20) + (1 << 20) }

// AnalyzeContext mirrors the Original cell and visible-palette analysis. Cell
// checks use hidden RGB; the global unique-color scan skips alpha-zero pixels.
// It does not prove strict indexed provenance, transparency or byte preservation.
func AnalyzeContext(ctx context.Context, img image.Image, target Target) (Analysis, error) {
	s, e := rasterconvert.New(ctx, img, 16<<20, 16384)
	if e != nil {
		return Analysis{}, e
	}
	if e = validateTarget(target); e != nil {
		return Analysis{}, e
	}
	palette := CanonicalPalette()
	out := Analysis{Issues: make([]Issue, 0, 4)}
	if s.Width == width && s.Height == height {
		for cy := 0; cy < height/8; cy++ {
			for cx := 0; cx < width/8; cx++ {
				if e = ctx.Err(); e != nil {
					return Analysis{}, e
				}
				var seen [16]bool
				colors, bright, mixed := 0, -1, false
				for y := 0; y < 8; y++ {
					for x := 0; x < 8; x++ {
						c, err := s.Pixel(cx*8+x, cy*8+y)
						if err != nil {
							return Analysis{}, err
						}
						code := nearestColor(c, palette)
						if !seen[code] {
							seen[code] = true
							colors++
						}
						if code != 0 && code != 8 {
							next := code >> 3
							if bright >= 0 && bright != next {
								mixed = true
							}
							bright = next
						}
					}
				}
				if colors > 2 || mixed {
					out.Issues = append(out.Issues, Issue{Severity: "error", Code: "SPECTRUM_CELL_COLORS", Message: fmt.Sprintf("Cell %d,%d exceeds Spectrum attribute limits", cx, cy), Rule: "cell.maxColors", Details: map[string]any{"x": cx, "y": cy}})
				}
			}
		}
	} else {
		out.Issues = append(out.Issues, Issue{Severity: "error", Code: "DIMENSIONS_MISMATCH", Message: fmt.Sprintf("%dx%d does not match 256x192 attribute screen", s.Width, s.Height), Rule: "dimensions", Details: map[string]any{"width": s.Width, "height": s.Height}})
	}
	seen := make([]uint64, 1<<18)
	count, outside := 0, 0
	for y := 0; y < s.Height; y++ {
		if e = ctx.Err(); e != nil {
			return Analysis{}, e
		}
		for x := 0; x < s.Width; x++ {
			c, err := s.Pixel(x, y)
			if err != nil {
				return Analysis{}, err
			}
			if c.A == 0 {
				continue
			}
			key := rasterconvert.Key(c)
			slot, bit := key>>6, uint64(1)<<(key&63)
			if seen[slot]&bit != 0 {
				continue
			}
			seen[slot] |= bit
			count++
			found := false
			for _, p := range palette {
				if c.R == p.R && c.G == p.G && c.B == p.B {
					found = true
					break
				}
			}
			if !found {
				outside++
			}
		}
	}
	if count > 15 {
		out.Issues = append(out.Issues, Issue{Severity: "error", Code: "TOO_MANY_COLORS", Message: fmt.Sprintf("%d visible colors exceed the 15-color display limit", count), Rule: "palette.displayColorLimit", Details: map[string]any{"actual": count, "maximum": 15}})
	}
	if outside > 0 {
		noun := "colors are"
		if outside == 1 {
			noun = "color is"
		}
		out.Issues = append(out.Issues, Issue{Severity: "error", Code: "COLOR_OUTSIDE_FIXED_PALETTE", Message: fmt.Sprintf("%d visible %s outside the target fixed palette", outside, noun), Rule: "palette.fixedColors", Details: map[string]any{"count": outside}})
	}
	out.Valid = len(out.Issues) == 0
	return out, ctx.Err()
}
