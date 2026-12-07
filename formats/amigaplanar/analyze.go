package amigaplanar

import (
	"context"
	"fmt"
	"image"

	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

// Issue describes a hardware limitation of the current RGBA image. Details are
// bounded scalar metadata, never a pixel list or borrowed source buffer.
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

// AnalysisBytes bounds RGB24 uniqueness scratch and the small owned issue report.
func AnalysisBytes(width, height int) (int64, error) {
	if _, e := PreparationBytes(width, height); e != nil {
		return 0, e
	}
	return 2<<20 + 16<<10, nil
}

// AnalyzeContext reports the actual RGBA geometry, visible palette/grid and
// binary-alpha rules. EHB base-register roles cannot be inferred from RGBA;
// Validate checks those when an explicit indexed raster is supplied instead.
func AnalyzeContext(ctx context.Context, img image.Image, p Profile) (Analysis, error) {
	s, e := rasterconvert.New(ctx, img, MaxPixels, 16384)
	if e != nil {
		return Analysis{}, conversionError(e)
	}
	m, e := ResolveProfile(p)
	if e != nil {
		return Analysis{}, e
	}
	out := Analysis{Issues: make([]Issue, 0, 4)}
	limit := dimensionLimit(m)
	if s.Width > limit || s.Height > limit {
		labels := map[string]string{"ocs-indexed": "OCS/ECS Lowres indexed", "ocs-hires-indexed": "OCS/ECS Hires indexed", "ocs-ehb": "OCS/ECS Extra Half-Brite Lowres", "ecs-superhires-indexed": "ECS SuperHires indexed", "aga-indexed": "AGA Lowres indexed", "aga-hires-indexed": "AGA Hires indexed", "aga-superhires-indexed": "AGA SuperHires indexed"}
		out.Issues = append(out.Issues, Issue{"error", "DIMENSIONS_MISMATCH", fmt.Sprintf("%dx%d is not valid for %s", s.Width, s.Height, labels[m.ModeID]), "dimensions", map[string]any{
			"actual": []int{s.Width, s.Height}, "allowed": [][2]int{},
			"range": map[string]int{"minWidth": 1, "maxWidth": limit, "minHeight": 1, "maxHeight": limit, "widthAlignment": 1, "heightAlignment": 1},
		}})
	}
	var seen []uint64
	if m.ModeID != "ocs-ehb" {
		seen = make([]uint64, 1<<18)
	}
	count, outside := 0, 0
	nonbinary := false
	grid := byte(255 / ((1 << m.ComponentBits) - 1))
	for y := 0; y < s.Height; y++ {
		if e := ctx.Err(); e != nil {
			return Analysis{}, e
		}
		for x := 0; x < s.Width; x++ {
			c, e := s.Pixel(x, y)
			if e != nil {
				return Analysis{}, conversionError(e)
			}
			nonbinary = nonbinary || c.A != 0 && c.A != 255
			if c.A == 0 || seen == nil {
				continue
			}
			key := rasterconvert.Key(c)
			slot, bit := key>>6, uint64(1)<<(key&63)
			if seen[slot]&bit != 0 {
				continue
			}
			seen[slot] |= bit
			count++
			if c.R%grid != 0 || c.G%grid != 0 || c.B%grid != 0 {
				outside++
			}
		}
	}
	if count > m.MaxColors {
		out.Issues = append(out.Issues, Issue{"error", "TOO_MANY_COLORS", fmt.Sprintf("%d visible colors exceed the %d-color display limit", count, m.MaxColors), "palette.displayColorLimit", map[string]any{"actual": count, "maximum": m.MaxColors}})
	}
	if outside > 0 {
		noun := "colors are"
		if outside == 1 {
			noun = "color is"
		}
		out.Issues = append(out.Issues, Issue{"error", "COLOR_OUTSIDE_COMPONENT_GRID", fmt.Sprintf("%d visible %s outside the target RGB component grid", outside, noun), "palette.rgbComponentPrecision", map[string]any{"count": outside, "precision": map[string]int{"redBits": m.ComponentBits, "greenBits": m.ComponentBits, "blueBits": m.ComponentBits}}})
	}
	if nonbinary {
		out.Issues = append(out.Issues, Issue{"error", "NON_BINARY_ALPHA", "Amiga transparency is one bit; alpha must be 0 or 255", "transparency.oneBit", nil})
	}
	if e := ctx.Err(); e != nil {
		return Analysis{}, e
	}
	out.Valid = len(out.Issues) == 0
	return out, nil
}
