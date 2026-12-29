package metadata

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"strconv"
)

// Difference describes one normalized value in a comparison. A nil side
// indicates absence. Present empty strings and list order are significant.
type Difference struct {
	Path   string   `json:"path"`
	Status string   `json:"status"`
	Before []string `json:"before"`
	After  []string `json:"after"`
}

// Diff compares normalized global and frame fields, playback, preview count,
// display orientation, density and color declarations in stable path order.
// Status is preserved, changed, lost or added. ICC profiles are represented
// by size and SHA-256. Native blocks and image pixels are never included.
// Values can contain personal information. A nil input is treated as empty.
func Diff(before, after *Metadata) []Difference {
	a, b := comparisonFields(before), comparisonFields(after)
	keys := slices.Collect(maps.Keys(a))
	for key := range b {
		if _, ok := a[key]; !ok {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	out := make([]Difference, 0, len(keys))
	for _, key := range keys {
		x, y := a[key], b[key]
		status := "preserved"
		switch {
		case x == nil:
			status = "added"
		case y == nil:
			status = "lost"
		case !slices.Equal(x, y):
			status = "changed"
		}
		out = append(out, Difference{Path: key, Status: status, Before: x, After: y})
	}
	return out
}

func comparisonFields(m *Metadata) map[string][]string {
	out := map[string][]string{}
	if m == nil {
		return out
	}
	fields := func(prefix string, v Fields) {
		for key, values := range v {
			out[prefix+string(key)] = append([]string{}, values...)
		}
	}
	fields("", m.Fields)
	for i, f := range m.FrameFields {
		fields(fmt.Sprintf("frame[%d].", i), f)
	}
	add := func(key, value string) {
		if value != "" {
			out[key] = []string{value}
		}
	}
	if t := m.Technical; t != nil {
		if t.DPI != nil {
			add("technical.dpi", fmt.Sprintf("%g × %g", t.DPI.X, t.DPI.Y))
		}
		if t.Orientation != 0 {
			add("technical.orientation", strconv.Itoa(t.Orientation))
		}
	}
	if c := m.Color; c != nil {
		if len(c.ICCProfile) > 0 {
			add("color.iccProfile", fmt.Sprintf("%d bytes, SHA-256 %x", len(c.ICCProfile), sha256.Sum256(c.ICCProfile)))
		}
		add("color.primaries", c.ColorPrimaries)
		add("color.transferFunction", c.TransferFunction)
	}
	if len(m.Previews) > 0 {
		add("previewCount", strconv.Itoa(len(m.Previews)))
	}
	if a := m.Animation; a != nil {
		add("animation.frameCount", strconv.Itoa(a.FrameCount))
		if n := plays(a); n != "unspecified" {
			add("animation.plays", n)
		}
		for i, ms := range a.FrameDurations {
			add(fmt.Sprintf("frame[%d].durationMs", i), strconv.FormatFloat(ms, 'g', -1, 64))
		}
	}
	return out
}
