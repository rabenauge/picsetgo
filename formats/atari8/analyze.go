package atari8

import (
	"context"
	"fmt"
	"image"
	"strings"

	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

type Target struct {
	FormatID string   `json:"formatId"`
	ModeID   string   `json:"modeId"`
	Profile  *Profile `json:"displayProfile"`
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
	Target Target  `json:"target"`
	Issues []Issue `json:"issues"`
}

func normalizeTarget(t Target) (Target, Mode, error) {
	if e := validateOptions(Options{FormatID: t.FormatID, ModeID: t.ModeID, Profile: t.Profile}); e != nil {
		return Target{}, Mode{}, e
	}
	m, e := ModeInfo(t.FormatID, t.ModeID)
	if e != nil {
		return Target{}, Mode{}, e
	}
	f, _ := findFormat(t.FormatID)
	p := ownedProfile(t.Profile)
	return Target{FormatID: f.ID, ModeID: m.ID, Profile: &p}, m, nil
}

// AnalysisBytes covers the fixed RGB membership bitset and bounded metadata.
func AnalysisBytes() int64 { return (1 << 21) + (64 << 10) }

func AnalyzeContext(ctx context.Context, img image.Image, target Target) (Analysis, error) {
	if e := validContext(ctx); e != nil {
		return Analysis{}, e
	}
	t, m, e := normalizeTarget(target)
	if e != nil {
		return Analysis{}, e
	}
	s, e := rasterconvert.New(ctx, img, 16<<20, 16384)
	if e != nil {
		return Analysis{}, e
	}
	palette := CanonicalPalette(t.Profile.VideoStandard)
	exact := make(map[uint32]byte, 256)
	for i, c := range palette {
		k := rasterconvert.Key(c)
		if _, ok := exact[k]; !ok {
			exact[k] = byte(i)
		}
	}
	seen := make([]byte, 1<<21)
	var codes [256]bool
	outside, count := 0, 0
	var hues, luminances uint16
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
			bit := byte(1 << (key & 7))
			if seen[key>>3]&bit != 0 {
				continue
			}
			seen[key>>3] |= bit
			code, ok := exact[key]
			if !ok {
				outside++
			} else if !codes[code] {
				codes[code] = true
				count++
				hues |= 1 << (code >> 4)
				luminances |= 1 << (code & 15)
			}
		}
	}
	issues := make([]Issue, 0, 4)
	if s.Width != m.Width || s.Height != m.Height {
		issues = append(issues, Issue{"error", "DIMENSIONS_MISMATCH", fmt.Sprintf("%dx%d does not match %s", s.Width, s.Height, m.Label), "dimensions", map[string]any{"width": s.Width, "height": s.Height}})
	}
	standard := standardLabel(t.Profile)
	if outside != 0 {
		words := "colors are"
		if outside == 1 {
			words = "color is"
		}
		issues = append(issues, Issue{"error", "COLOR_OUTSIDE_REGISTER_PALETTE", fmt.Sprintf("%d visible %s not an exact %s GTIA color", outside, words, standard), "palette.registers", map[string]any{"count": outside}})
	}
	if count > m.MaxColors {
		issues = append(issues, Issue{"error", "TOO_MANY_COLORS", fmt.Sprintf("%d native colors exceed the %d-color display limit", count, m.MaxColors), "palette.displayColorLimit", map[string]any{"actual": count, "maximum": m.MaxColors}})
	}
	if m.ID == "gtia-9" && hues&(hues-1) != 0 {
		issues = append(issues, Issue{"error", "ATARI8_REGISTER_STRUCTURE", "GTIA 9 requires one hue shared by sixteen luminances", "palette.registers", nil})
	}
	if m.ID == "gtia-11" && luminances&(luminances-1) != 0 {
		issues = append(issues, Issue{"error", "ATARI8_REGISTER_STRUCTURE", "GTIA 11 requires one luminance shared by sixteen hues", "palette.registers", nil})
	}
	if e = ctx.Err(); e != nil {
		return Analysis{}, e
	}
	return Analysis{Valid: len(issues) == 0, Target: t, Issues: issues}, nil
}

func standardLabel(p *Profile) string {
	if p.VideoStandard == "" {
		return "PAL"
	}
	return strings.ToUpper(p.VideoStandard)
}
