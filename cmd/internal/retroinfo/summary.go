// Package retroinfo prepares compact, read-only views of retro metadata for
// the command line and browser. The registry retains the full declarations.
package retroinfo

import "github.com/rabenauge/picsetgo/metadata"

// MaxCycles bounds the number of declarations listed by both interfaces.
const MaxCycles = 64

type Summary struct {
	metadata.RetroMetadata
	PaletteSize      int            `json:"paletteSize,omitempty"`
	CycleCount       int            `json:"cycleCount,omitempty"`
	ActiveCycles     int            `json:"activeCycles,omitempty"`
	ComponentCounts  map[string]int `json:"componentCounts,omitempty"`
	ScanlineRows     map[string]int `json:"scanlineRows,omitempty"`
	ColorModel       string         `json:"colorModel,omitempty"`
	Interlaced       *bool          `json:"interlaced,omitempty"`
	PixelAspectRatio *float64       `json:"pixelAspectRatio,omitempty"`
	FrameCount       int            `json:"frameCount,omitempty"`
}

// ForCLI keeps large tables out of the text output. The technical section
// and animation timing are already printed separately.
func ForCLI(m *metadata.Metadata) *Summary {
	r := m.Retro
	if r == nil {
		return nil
	}
	s := &Summary{
		RetroMetadata:   *r,
		PaletteSize:     len(r.Palette),
		CycleCount:      len(r.ColorCycling),
		ComponentCounts: make(map[string]int),
		ScanlineRows:    make(map[string]int),
	}
	s.Palette = nil
	s.ColorRegisters = nil
	s.ColorCycling = nil
	s.NativeComponents = nil
	s.ScanlinePalettes = nil
	for _, c := range r.ColorCycling {
		if c.Active {
			s.ActiveCycles++
		}
	}
	for _, c := range r.NativeComponents {
		s.ComponentCounts[c.Name]++
	}
	for _, p := range r.ScanlinePalettes {
		s.ScanlineRows[p.Source] += len(p.Lines)
	}
	return s
}

// ForBrowser includes display properties and bounds the number of swatches
// and cycle controls sent across the worker boundary.
func ForBrowser(m *metadata.Metadata) *Summary {
	s := ForCLI(m)
	if s == nil {
		return nil
	}
	if t := m.Technical; t != nil {
		s.ColorModel, s.Interlaced, s.PixelAspectRatio = t.ColorModel, t.Interlaced, t.PixelAspectRatio
	}
	if m.Animation != nil {
		s.FrameCount = m.Animation.FrameCount
	}
	r := m.Retro
	s.Palette = r.Palette[:min(len(r.Palette), 256)]
	s.ColorRegisters = r.ColorRegisters[:min(len(r.ColorRegisters), 256)]
	s.ColorCycling = r.ColorCycling[:min(len(r.ColorCycling), MaxCycles)]
	return s
}
