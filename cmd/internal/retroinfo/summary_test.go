package retroinfo

import (
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func TestBoundedSummaryRetainsTotalsAndSource(t *testing.T) {
	r := &metadata.RetroMetadata{
		Palette:          make([]string, 300),
		ColorRegisters:   make([]metadata.ColorRegister, 300),
		ColorCycling:     make([]metadata.ColorCycle, 100),
		ScanlinePalettes: []metadata.ScanlinePalette{{Source: "PCHG", Lines: make([]metadata.PaletteLine, 5)}},
		NativeComponents: []metadata.NativeComponent{{Name: "BODY"}, {Name: "DLTA"}, {Name: "DLTA"}},
	}
	r.ColorCycling[99].Active = true
	m := &metadata.Metadata{Retro: r}
	s := ForBrowser(m)
	if len(s.Palette) != 256 || len(s.ColorRegisters) != 256 || len(s.ColorCycling) != 64 ||
		s.PaletteSize != 300 || s.CycleCount != 100 || s.ActiveCycles != 1 || s.ComponentCounts["DLTA"] != 2 ||
		s.ScanlineRows["PCHG"] != 5 || s.NativeComponents != nil || s.ScanlinePalettes != nil {
		t.Fatal("incorrect browser summary")
	}
	c := ForCLI(m)
	if c.Palette != nil || c.ColorRegisters != nil || c.ColorCycling != nil || c.CycleCount != 100 || c.ActiveCycles != 1 {
		t.Fatal("CLI did not summarize large tables")
	}
	if len(r.Palette) != 300 || len(r.ColorCycling) != 100 || len(r.NativeComponents) != 3 || len(r.ScanlinePalettes) != 1 {
		t.Fatal("summary changed the source")
	}
}
