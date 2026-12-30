package iff_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/iff"
)

func TestPaletteEditsPreserveChunkBytes(t *testing.T) {
	for _, kind := range []string{"ILBM", "ACBM", "PBM "} {
		raster := "BODY"
		if kind == "ACBM" {
			raster = "ABIT"
		}
		build := func(rgb byte) []byte {
			return form(kind, bitmapHeader(), chunk("TEXT", []byte{0xfe}, 0xf3), chunk("CMAP", []byte{0, 1, 2, rgb, 4, 5, 6, 7, 8}, 0x9a),
				chunk("PCHG", []byte{7}, 0x7d), chunk("CRNG", []byte{0, 0, 0, 1, 0, 1, 0, 1}, 0), chunk(raster, []byte{0x11, 2, 3}, 0xb0))
		}
		for _, raw := range []string{`{"palette":["#000102","#ff0405ff","#060708"]}`, `{"colorRegisters":[{"index":1,"value":16712709}]}`} {
			var patch iff.PalettePatch
			if err := json.Unmarshal([]byte(raw), &patch); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := iff.RewritePalette(t.Context(), bytes.NewReader(build(3)), &out, patch); err != nil || !bytes.Equal(out.Bytes(), build(255)) {
				t.Fatalf("%s %s: %x %v", kind, raw, out.Bytes(), err)
			}
		}
	}
}

func TestPaletteAnimation(t *testing.T) {
	build := func(v byte) []byte {
		f0 := form("ILBM", bitmapHeader(), chunk("CMAP", []byte{0, 0, 0}, 0xaa), chunk("BODY", []byte{0}, 0xab))
		f1 := form("ILBM", chunk("CMAP", []byte{v, 0, 0}, 0xbb), chunk("DLTA", []byte{0x22}, 0xbc))
		return form("ANIM", f0, f1)
	}
	var out bytes.Buffer
	if err := iff.RewritePalette(t.Context(), bytes.NewReader(build(5)), &out, iff.PalettePatch{Frame: new(1), Palette: []string{"#aa0000"}}); err != nil || !bytes.Equal(out.Bytes(), build(0xaa)) {
		t.Fatalf("frame edit %v", err)
	}
}

func TestPaletteInvalid(t *testing.T) {
	cmap := chunk("CMAP", []byte{0, 0, 0}, 0xab)
	src := form("ILBM", bitmapHeader(), cmap)
	valid := iff.PalettePatch{Palette: []string{"#010203"}}
	check := func(src []byte, patch iff.PalettePatch) {
		t.Helper()
		var out bytes.Buffer
		if err := iff.RewritePalette(t.Context(), bytes.NewReader(src), &out, patch); err == nil || out.Len() != 0 {
			t.Errorf("accepted %+v or wrote %d bytes: %v", patch, out.Len(), err)
		}
	}
	for _, s := range [][]byte{form("ILBM", bitmapHeader(), cmap, cmap), form("ILBM", bitmapHeader()), form("RGB8", bitmapHeader(), cmap), src[:len(src)-1]} {
		check(s, valid)
	}
	for _, p := range []iff.PalettePatch{
		{}, {Palette: []string{"#aabbcc00"}}, {Palette: []string{"#112233", "#123456"}}, {Palette: []string{"#11xx33"}},
		{Frame: new(-1), Palette: valid.Palette}, {Frame: new(0), Palette: valid.Palette},
		{ColorRegisters: []metadata.ColorRegister{{Index: 1}}}, {ColorRegisters: []metadata.ColorRegister{{Value: 1 << 24}}},
		{ColorRegisters: []metadata.ColorRegister{{Index: 0}, {Index: 0}}},
		{ColorRegisters: []metadata.ColorRegister{{Index: 0}}, Palette: valid.Palette},
	} {
		check(src, p)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := iff.RewritePalette(ctx, bytes.NewReader(src), io.Discard, valid); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled = %v", err)
	}
}

func TestPaletteRealImages(t *testing.T) {
	for _, name := range []string{"ilbm_ehb_6plane.iff", "ilbm_ham8_aga_gradient.iff", "ilbm_5plane_32color_byterun1.iff"} {
		b, err := os.ReadFile("../../testimgs/iff/" + name)
		if err != nil {
			t.Fatal(err)
		}
		m, err := (iff.Adapter{}).Read(t.Context(), bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		v := m.Retro.ColorRegisters[0].Value ^ 0xffffff
		var out bytes.Buffer
		if err := iff.RewritePalette(t.Context(), bytes.NewReader(b), &out, iff.PalettePatch{ColorRegisters: []metadata.ColorRegister{{Value: v}}}); err != nil {
			t.Fatal(err)
		}
		m, err = (iff.Adapter{}).Read(t.Context(), bytes.NewReader(out.Bytes()))
		if err != nil || m.Retro.ColorRegisters[0].Value != v || len(b) != out.Len() {
			t.Fatalf("%s: %v", name, err)
		}
		n := 0
		for i, c := range out.Bytes() {
			if b[i] != c {
				n++
			}
		}
		if n != 3 {
			t.Fatalf("%s changed %d bytes", name, n)
		}
	}
}
