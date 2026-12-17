package iff_test

import (
	"bytes"
	"encoding/binary"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func inspectRetro(t *testing.T, data []byte) *metadata.Metadata {
	t.Helper()
	m, err := registry(t).Read(t.Context(), "iff", bytes.NewReader(data))
	if err != nil || m.Retro == nil {
		t.Fatalf("missing retro metadata: %v, %v", m, err)
	}
	return m
}

func TestRetroBitmap(t *testing.T) {
	b := bitmapHeader()
	b[16], b[17], b[21] = 8, 2, 1
	copy(b[22:], []byte{10, 11, 1, 64, 0, 200})
	src := form("ILBM", chunk("CAMG", []byte{0, 2, 0x98, 4}, 0), b,
		chunk("CMAP", []byte{0, 0, 0, 0x11, 0xfe, 0x90}, 0),
		chunk("GRAB", []byte{0xff, 0xfc, 0, 0}, 0), chunk("BODY", []byte{0xff}, 0xbd))
	m := inspectRetro(t, src)
	r := m.Retro
	if r.NativeWidth != 23 || r.NativeHeight != 4 || r.PageWidth != 320 || r.PageHeight != 200 || r.Bitplanes != 8 ||
		r.Platform != "Amiga" || r.ModeID == nil || *r.ModeID != 0x29804 || r.DisplayMode != "Hires" || r.VideoStandard != "PAL" ||
		r.Chipset != "AGA" || m.Technical.ColorModel != "HAM8" || !*m.Technical.Interlaced || *m.Technical.PixelAspectRatio != 10.0/11 {
		t.Fatalf("unexpected display %+v / %+v", r, m.Technical)
	}
	if r.Hotspot == nil || *r.Hotspot != (metadata.FrameOffset{X: -4}) || !slices.Equal(r.Palette, []string{"#000000ff", "#11fe90ff"}) ||
		!slices.Equal(r.ColorRegisters, []metadata.ColorRegister{{}, {Index: 1, Value: 0x11fe90}}) {
		t.Fatalf("unexpected palette or hotspot %+v", r)
	}
	if len(m.Native) != 4 || len(r.NativeComponents) != 5 {
		t.Fatal(m.Native, r.NativeComponents)
	}
	for i, c := range r.NativeComponents {
		if c.Offset == nil || c.Size == nil {
			t.Fatalf("no range for %v", c)
		}
		start := *c.Offset
		if string(src[start-8:start-4]) != c.Name {
			t.Fatal(c)
		}
		if i < 4 {
			if c.NativeIndex == nil || *c.NativeIndex != i || !bytes.Equal(m.Native[i].Data, src[start:start+*c.Size]) {
				t.Fatal(c)
			}
		} else if c.NativeIndex != nil || c.Name != "BODY" || *c.Size != 1 || start != int64(len(src)-2) {
			t.Fatal(c)
		}
	}
}

func TestRetroModes(t *testing.T) {
	for _, tc := range []struct {
		kind              string
		mode              uint32
		display, standard string
		planes            int
	}{
		{"ILBM", 0, "Lowres", "", 2}, {"ACBM", 0x19020, "SuperHires", "NTSC", 2}, {"PBM ", 0x800, "", "", 0},
	} {
		m := inspectRetro(t, form(tc.kind, bitmapHeader(), chunk("CAMG", binary.BigEndian.AppendUint32(nil, tc.mode), 0)))
		r := m.Retro
		if r.ModeID == nil || *r.ModeID != tc.mode || r.DisplayMode != tc.display || r.VideoStandard != tc.standard || r.Bitplanes != tc.planes || r.Chipset != "" || tc.kind == "PBM " && r.Platform != "" {
			t.Fatal(tc, r)
		}
	}
	m := inspectRetro(t, form("ILBM", bitmapHeader()))
	if m.Retro.ModeID != nil || m.Retro.DisplayMode != "" || m.Technical.Interlaced != nil {
		t.Fatal(m.Retro)
	}
}

func TestRetroCycles(t *testing.T) {
	src := form("ILBM", bitmapHeader(),
		chunk("CRNG", []byte{0, 0, 0x40, 0, 0, 3, 0, 3}, 0),
		chunk("CCRT", []byte{0xff, 0xff, 1, 2, 0, 0, 0x13, 0x88, 0, 0, 0, 1, 0, 0}, 0),
		chunk("DRNG", []byte{10, 15, 0x10, 0, 0, 1, 1, 1, 10, 1, 2, 3, 15, 0}, 0),
		chunk("CRNG", []byte{0, 0, 0, 36, 0, 1, 1, 2}, 0),
		chunk("DRNG", []byte{0, 1, 0x10, 0, 0, 1, 0, 2, 0, 1, 0, 0}, 0))
	m := inspectRetro(t, src)
	c := m.Retro.ColorCycling
	if len(c) != 5 || !c[0].Active || !c[0].Reverse || c[0].Ticks != 1 || c[0].TimeBase != 60 || !c[1].Active || c[1].Reverse || c[1].Ticks != 5000000001 || c[1].TimeBase != 1000000 || c[3].Active || c[4].Active {
		t.Fatal(c)
	}
	if !c[2].Active || c[2].Low != 10 || c[2].High != 15 || len(c[2].Cells) != 2 || c[2].Cells[0].Color != "#010203ff" || c[2].Cells[1].Cell != 15 || *c[2].Cells[1].Register != 0 {
		t.Fatal(c[2])
	}
	for i, v := range c {
		if v.NativeIndex == nil || *v.NativeIndex != i+1 || v.Source != m.Native[i+1].Name {
			t.Fatal(v)
		}
	}
}

func TestRetroMalformedOptionalChunks(t *testing.T) {
	chunks := [][]byte{bitmapHeader()}
	ids := []string{"CAMG", "GRAB", "CRNG", "CCRT", "DRNG", "PCHG", "SHAM", "CTBL", "DPAN"}
	for _, id := range ids {
		chunks = append(chunks, chunk(id, []byte{0x42}, 0xba))
	}
	src := form("ILBM", chunks...)
	m := inspectRetro(t, src)
	if len(m.Native) != len(chunks) || len(m.Retro.ColorCycling) != 0 || m.Retro.Hotspot != nil {
		t.Fatal(m)
	}
	for _, id := range ids {
		if !strings.Contains(strings.Join(m.Warnings, " "), id) {
			t.Errorf("no warning for %s", id)
		}
	}
	var out bytes.Buffer
	err := registry(t).Update(t.Context(), "iff", bytes.NewReader(src), &out, metadata.Patch{{Field: metadata.Title, Op: metadata.Set, Values: []string{"changed"}}})
	if err != nil || !bytes.Equal(out.Bytes()[12:len(src)], src[12:]) {
		t.Fatal("metadata edit changed original chunks", err)
	}
}

func TestRetroRealHAM(t *testing.T) {
	src, err := os.ReadFile("../../testimgs/iff/ilbm_ham8_aga_gradient.iff")
	if err != nil {
		t.Fatal(err)
	}
	m := inspectRetro(t, src)
	if m.Retro.Bitplanes != 8 || m.Retro.Chipset != "AGA" || m.Technical.ColorModel != "HAM8" || len(m.Retro.Palette) != 64 {
		t.Fatal(m.Retro)
	}
}

func TestRetroScanlinePalettes(t *testing.T) {
	// One Huffman-coded RGB444 replacement on line 0.
	pchg := []byte{0, 1, 0, 1, 0, 0, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 0, 0, 1,
		0, 0, 0, 10, 0, 0, 0, 8, 1, 1, 0, 0x12, 1, 0x80, 0, 0, 0xff, 0xfa, 0x15, 0x9e, 0, 0}
	row := make([]byte, 32)
	row[0], row[1] = 0xa, 0xbc
	sham := append([]byte{0, 0}, row...)
	sham = append(sham, row...)
	m := inspectRetro(t, form("ILBM", bitmapHeader(), chunk("CTBL", row, 0), chunk("SHAM", sham, 0),
		chunk("PCHG", pchg, 0), chunk("CAMG", []byte{0, 0, 0, 4}, 0)))
	p := m.Retro.ScanlinePalettes
	if len(p) != 3 || p[0].Source != "CTBL" || p[0].Lines[0].Changes[0].Color != "#aabbccff" ||
		p[1].Lines[0].Changes[0].Color != "#000000ff" || p[1].Lines[1].Line != 2 ||
		p[2].NativeIndex != 3 || p[2].Lines[0].Changes[0].Index != 1 || p[2].Lines[0].Changes[0].Color != "#220011ff" {
		t.Fatal(p)
	}
}

func TestRetroANIM(t *testing.T) {
	b := bitmapHeader()
	b[17] = 2
	dpan := chunk("DPAN", []byte{0, 4, 0, 7, 0, 0, 0, 1}, 0)
	inner := form("ILBM", b, chunk("CMAP", []byte{0, 0, 0}, 0), chunk("GRAB", []byte{0, 0, 0, 2}, 0), chunk("BODY", []byte{1, 2}, 0))
	second := form("ILBM", chunk("CMAP", []byte{255, 0, 0}, 0), chunk("GRAB", []byte{0, 0, 0, 3}, 0), chunk("DLTA", []byte{0xaa}, 0xbd))
	src := form("ANIM", form("ILBM", dpan, inner), second)
	m := inspectRetro(t, src)
	r := m.Retro
	if r.Masking == nil || *r.Masking != 2 || r.TransparentIndex == nil || *r.TransparentIndex != 0 ||
		r.Hotspot == nil || r.Hotspot.Y != 2 || !slices.Equal(r.Palette, []string{"#000000ff"}) {
		t.Fatal(r)
	}
	if r.DPAN == nil || r.DPAN.Version != 4 || r.DPAN.FrameCount != 7 || r.DPAN.Flags != 1 || m.Animation.FrameCount != 2 {
		t.Fatal(r.DPAN, m.Animation)
	}
	last := r.NativeComponents[len(r.NativeComponents)-1]
	if last.Frame == nil || *last.Frame != 1 || last.Name != "DLTA" || *last.Offset != int64(len(src)-2) {
		t.Fatal(last)
	}
}

func TestRetroPCHGAlphaAndLimit(t *testing.T) {
	// An oversized declaration must not prevent inspection of a valid table.
	oversized := make([]byte, 20)
	binary.BigEndian.PutUint32(oversized[16:], 0xffffffff)
	pchg := []byte{0, 0, 0, 6, 0xff, 0xff, 0, 1, 0, 1, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1,
		0x80, 0, 0, 0, 0, 1, 0, 0, 0x44, 0x11, 0x33, 0x22}
	m := inspectRetro(t, form("ILBM", bitmapHeader(), chunk("PCHG", oversized, 0), chunk("PCHG", pchg, 0)))
	p := m.Retro.ScanlinePalettes
	if len(m.Warnings) != 1 || !strings.Contains(m.Warnings[0], "limit") || len(p) != 1 || len(p[0].Lines) != 1 ||
		p[0].Lines[0].Line != -1 || !slices.Equal(p[0].Lines[0].Changes, []metadata.PaletteChange{{Index: 0, Color: "#11223344"}}) {
		t.Fatal(m.Warnings, p)
	}
}

func TestRetroCycleInvalidTiming(t *testing.T) {
	m := inspectRetro(t, form("ILBM", bitmapHeader(),
		chunk("CCRT", []byte{0, 1, 0, 1, 0xff, 0xff, 0xff, 0xff, 0, 0, 0, 1, 0, 0}, 0),
		chunk("DRNG", []byte{0, 1, 0xff, 0xff, 0, 1, 0, 2, 0, 1, 1, 0}, 0)))
	if len(m.Retro.ColorCycling) != 2 {
		t.Fatal(m.Retro)
	}
	for _, c := range m.Retro.ColorCycling {
		if c.Active || c.Ticks != 0 || c.TimeBase != 0 {
			t.Errorf("invalid interval exposed as valid: %+v", c)
		}
	}
}

func FuzzRetroDeclarations(f *testing.F) {
	f.Add("DRNG", []byte{0, 1, 0x10, 0, 0, 1, 0, 2, 0, 1, 1, 0})
	f.Add("PCHG", []byte{0, 0, 0, 1, 0, 0, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 0, 0, 1, 0x80, 0, 0, 0, 1, 0, 0x1f, 0})
	f.Add("SHAM", make([]byte, 34))
	f.Add("CCRT", make([]byte, 14))
	f.Fuzz(func(t *testing.T, id string, data []byte) {
		switch id {
		case "CAMG", "GRAB", "CRNG", "CCRT", "DRNG", "PCHG", "SHAM", "CTBL", "DPAN":
		default:
			return
		}
		src := form("ILBM", bitmapHeader(), chunk(id, data, 0x7f))
		m := inspectRetro(t, src)
		if len(m.Native) != 2 || !bytes.Equal(m.Native[1].Data, data) {
			t.Fatalf("lost original %s", id)
		}
	})
}
