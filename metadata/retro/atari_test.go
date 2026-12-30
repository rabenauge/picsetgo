package retro_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/retro"
)

func TestRewriteAtariReferenceScreens(t *testing.T) {
	files, err := filepath.Glob("../../testimgs/atarist/*.*")
	if err != nil {
		t.Fatal(err)
	}
	var checked int
	for _, path := range files {
		format, off := "degas", 2
		switch filepath.Ext(path) {
		case ".neo":
			format, off = "neochrome", 4
		case ".pi1", ".pi2", ".pi3", ".pc1", ".pc2", ".pc3":
		default:
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		m, err := (retro.Adapter{Format: format}).Read(t.Context(), bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range []retro.AtariPatch{{Palette: m.Retro.Palette}, {ColorRegisters: m.Retro.ColorRegisters}} {
			var out bytes.Buffer
			if err := retro.RewriteAtari(t.Context(), format, bytes.NewReader(raw), &out, p); err != nil || !bytes.Equal(out.Bytes(), raw) {
				t.Fatalf("identity rewrite %s: %v", path, err)
			}
		}
		p := retro.AtariPatch{ColorRegisters: []metadata.ColorRegister{{Index: 15, Value: 0xcafe}, {Index: 0, Value: 0x0888}}}
		var out bytes.Buffer
		if err := retro.RewriteAtari(t.Context(), format, bytes.NewReader(raw), &out, p); err != nil {
			t.Fatal(path, err)
		}
		want := bytes.Clone(raw)
		binary.BigEndian.PutUint16(want[off+30:], 0xcafe)
		binary.BigEndian.PutUint16(want[off:], 0x0888)
		if !bytes.Equal(out.Bytes(), want) {
			t.Fatalf("%s changed data outside selected register words", path)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("missing Atari reference screens")
	}
}

func TestAtariPalette(t *testing.T) {
	for _, format := range []string{"degas", "neochrome"} {
		off, size := 2, 32066
		if format == "neochrome" {
			off, size = 4, 32128
		}
		raw := bytes.Repeat([]byte{0xab}, size)
		clear(raw[:off])
		raw[off-1] = 1
		p := retro.AtariPatch{Palette: []string{"#000000ff", "#24486dff", "#91b6daff", "#ffffffff"}}
		var out bytes.Buffer
		if err := retro.RewriteAtari(t.Context(), format, bytes.NewReader(raw), &out, p); err != nil {
			t.Fatal(err)
		}
		want := bytes.Clone(raw)
		for i, v := range []uint16{0xa888, 0xa9ab, 0xacde, 0xafff} {
			binary.BigEndian.PutUint16(want[off+2*i:], v)
		}
		if !bytes.Equal(out.Bytes(), want) {
			t.Fatalf("changed reserved bits or unused bytes: %x", out.Bytes()[:off+32])
		}
		m, err := (retro.Adapter{Format: format}).Read(t.Context(), &out)
		if err != nil || !slices.Equal(m.Retro.Palette, p.Palette) {
			t.Fatal(m, err)
		}
	}
}

func TestAtariPolarity(t *testing.T) {
	raw := make([]byte, 32034)
	raw[1], raw[2], raw[3] = 2, 0xa5, 0xfa
	p := retro.AtariPatch{Palette: []string{"#ffffffff", "#000000ff"}}
	var out bytes.Buffer
	if err := retro.RewriteAtari(t.Context(), "degas", bytes.NewReader(raw), &out, p); err != nil {
		t.Fatal(err)
	}
	raw[3] |= 1
	if !bytes.Equal(raw, out.Bytes()) {
		t.Fatal("polarity changed more than one bit")
	}
}

func TestAtariInvalidPatch(t *testing.T) {
	raw := make([]byte, 32034)
	raw[1] = 1
	for _, p := range []retro.AtariPatch{
		{},
		{ColorRegisters: []metadata.ColorRegister{{Index: 16}}},
		{ColorRegisters: []metadata.ColorRegister{{Value: 65536}}},
		{ColorRegisters: []metadata.ColorRegister{{Index: 1}, {Index: 1}}},
		{ColorRegisters: []metadata.ColorRegister{{Index: 1}}, Palette: []string{"#ffffffff"}},
		{Palette: []string{"#ffffffff"}},
		{Palette: []string{"#ffffffff", "#ffffffff", "#ffffffff", "#abcdef00"}},
		{Palette: []string{"#ffffffff", "#ffffffff", "#ffffffff", "#abcdefFF"}},
		{Palette: []string{"#ffffffff", "#ffffffff", "#ffffffff", "not-color"}},
	} {
		var out bytes.Buffer
		if err := retro.RewriteAtari(t.Context(), "degas", bytes.NewReader(raw), &out, p); !errors.Is(err, metadata.ErrInvalidPatch) || out.Len() != 0 {
			t.Fatalf("patch %+v: %v, %d bytes", p, err, out.Len())
		}
	}
}

func TestAtariInputs(t *testing.T) {
	p := retro.AtariPatch{ColorRegisters: []metadata.ColorRegister{{Index: 0, Value: 0}}}
	for _, tc := range []struct {
		format string
		data   []byte
	}{
		{"atari8-scr", make([]byte, 960)}, {"atari8-scr", make([]byte, 1024)},
		{"degas", make([]byte, 32128)}, {"neochrome", make([]byte, 32034)},
		{"degas", append([]byte{0x80}, make([]byte, 256)...)}, {"degas", make([]byte, 1<<20+1)},
	} {
		var out bytes.Buffer
		if err := retro.RewriteAtari(t.Context(), tc.format, bytes.NewReader(tc.data), &out, p); !errors.Is(err, metadata.ErrUnsupported) || out.Len() != 0 {
			t.Fatalf("%s, %d: %v, %d bytes", tc.format, len(tc.data), err, out.Len())
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := retro.RewriteAtari(ctx, "degas", bytes.NewReader(make([]byte, 32034)), io.Discard, p); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestAtariPatchJSON(t *testing.T) {
	var p retro.AtariPatch
	if err := json.Unmarshal([]byte(`{"colorRegisters":[{"index":0,"value":0}]}`), &p); err != nil || len(p.ColorRegisters) != 1 || p.ColorRegisters[0] != (metadata.ColorRegister{}) {
		t.Fatal(err, p)
	}
	for _, bad := range []string{`{"colorRegisters":[{}]}`, `{"colorRegisters":[{"index":0}]}`, `{"colorRegisters":[{"value":1}]}`, `{"colorRegisters":[{"index":0,"value":0,"extra":false}]}`} {
		if err := json.Unmarshal([]byte(bad), &p); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}

func TestAtariMonochromeNEO(t *testing.T) {
	raw := make([]byte, 32128)
	raw[3], raw[5] = 2, 1
	p := retro.AtariPatch{Palette: []string{"#000000ff", "#ffffffff"}}
	var out bytes.Buffer
	if err := retro.RewriteAtari(t.Context(), "neochrome", bytes.NewReader(raw), &out, p); err != nil || !bytes.Equal(raw, out.Bytes()) {
		t.Fatal("fixed palette changed", err)
	}
	slices.Reverse(p.Palette)
	out.Reset()
	if err := retro.RewriteAtari(t.Context(), "neochrome", bytes.NewReader(raw), &out, p); !errors.Is(err, metadata.ErrInvalidPatch) || out.Len() != 0 {
		t.Fatal("accepted reversed palette", err)
	}
}
