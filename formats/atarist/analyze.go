package atarist

import (
	"context"
	"fmt"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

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

// AnalysisBytes bounds the RGB24 presence bitset and small issue/profile metadata.
func AnalysisBytes() int64 { return (2 << 20) + (64 << 10) }

// roundedGrid uses the exact rounded hardware levels, including ST's uneven
// 36/37 spacing. Equidistant byte values select the lower level as in Original.
func roundedGrid(v byte, bits int) byte {
	maximum := (1 << bits) - 1
	n := int(v) * maximum
	lowerIndex, upperIndex := n/255, (n+254)/255
	lower, upper := (lowerIndex*255+maximum/2)/maximum, (upperIndex*255+maximum/2)/maximum
	if int(v)-lower <= upper-int(v) {
		return byte(lower)
	}
	return byte(upper)
}
func quantizeNative(c color.NRGBA, bits int) color.NRGBA {
	return color.NRGBA{R: roundedGrid(c.R, bits), G: roundedGrid(c.G, bits), B: roundedGrid(c.B, bits), A: 255}
}
func modeLabel(m Mode) string {
	name := "Low"
	if m.ModeID == "st-medium" {
		name = "Medium"
	} else if m.ModeID == "st-high" {
		name = "High"
	}
	return fmt.Sprintf("ST %s %dx%dx%d", name, m.Width, m.Height, m.MaxColors)
}

// AnalyzeContext reports actual modeAnalysis rules; alpha strictness is a caller
// semantic. Alpha-zero RGB is hidden here, but participates in explicit Convert.
func AnalyzeContext(ctx context.Context, img image.Image, target Target) (Analysis, error) {
	s, e := rasterconvert.New(ctx, img, 16<<20, 16384)
	if e != nil {
		return Analysis{}, e
	}
	m, e := ResolveTarget(target)
	if e != nil {
		return Analysis{}, e
	}
	out := Analysis{Issues: make([]Issue, 0, 4)}
	if s.Width != m.Width || s.Height != m.Height {
		out.Issues = append(out.Issues, Issue{Severity: "error", Code: "DIMENSIONS_MISMATCH", Message: fmt.Sprintf("%dx%d does not match %s", s.Width, s.Height, modeLabel(m)), Rule: "dimensions", Details: map[string]any{"width": s.Width, "height": s.Height}})
	}
	seen := make([]uint64, 1<<18)
	count, outsideGrid, outsideFixed := 0, 0, 0
	for y := 0; y < s.Height; y++ {
		if e = ctx.Err(); e != nil {
			return Analysis{}, e
		}
		for x := 0; x < s.Width; x++ {
			c, e := s.Pixel(x, y)
			if e != nil {
				return Analysis{}, e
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
			if m.ComponentBits != 0 {
				q := quantizeNative(c, m.ComponentBits)
				if c.R != q.R || c.G != q.G || c.B != q.B {
					outsideGrid++
				}
			}
			if m.ModeID == "st-high" && key != 0 && key != 0xffffff {
				outsideFixed++
			}
		}
	}
	if count > m.MaxColors {
		out.Issues = append(out.Issues, Issue{Severity: "error", Code: "TOO_MANY_COLORS", Message: fmt.Sprintf("%d visible colors exceed the %d-color display limit", count, m.MaxColors), Rule: "palette.displayColorLimit", Details: map[string]any{"actual": count, "maximum": m.MaxColors}})
	}
	if outsideGrid > 0 {
		noun := "colors are"
		if outsideGrid == 1 {
			noun = "color is"
		}
		out.Issues = append(out.Issues, Issue{Severity: "error", Code: "COLOR_OUTSIDE_COMPONENT_GRID", Message: fmt.Sprintf("%d visible %s outside the target RGB component grid", outsideGrid, noun), Rule: "palette.rgbComponentPrecision", Details: map[string]any{"count": outsideGrid, "precision": map[string]int{"redBits": m.ComponentBits, "greenBits": m.ComponentBits, "blueBits": m.ComponentBits}}})
	}
	if outsideFixed > 0 {
		noun := "colors are"
		if outsideFixed == 1 {
			noun = "color is"
		}
		out.Issues = append(out.Issues, Issue{Severity: "error", Code: "COLOR_OUTSIDE_FIXED_PALETTE", Message: fmt.Sprintf("%d visible %s outside the target fixed palette", outsideFixed, noun), Rule: "palette.fixedColors", Details: map[string]any{"count": outsideFixed}})
	}
	out.Valid = len(out.Issues) == 0
	return out, ctx.Err()
}
