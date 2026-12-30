// Package testmeta supplies matching Go inputs and expected CLI and Wasm results.
package testmeta

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/iff"
	"github.com/rabenauge/picsetgo/metadata/retro"
	"github.com/rabenauge/picsetgo/metadata/texture"
)

// NativeEdit pairs a public JSON patch with the complete result of applying
// the corresponding typed Go operation, independently of command dispatch.
type NativeEdit struct {
	Format         string
	Input, Output  []byte
	Patch, Invalid string
}

// NativeEdits exercises each family of native metadata operations. root is
// the testimgs directory.
func NativeEdits(t testing.TB, root string) []NativeEdit {
	t.Helper()
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var cases []NativeEdit
	add := func(key string, input []byte, patch any, invalid string) {
		t.Helper()
		p, err := json.Marshal(patch)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		src := bytes.NewReader(input)
		switch v := patch.(type) {
		case []texture.PVRChange:
			err = texture.RewritePVRBlocks(t.Context(), src, &out, v)
		case iff.PalettePatch:
			err = iff.RewritePalette(t.Context(), src, &out, v)
		case retro.AtariPatch:
			err = retro.RewriteAtari(t.Context(), key, src, &out, v)
		case retro.ScreenPatch:
			err = retro.RewriteScreen(t.Context(), key, src, &out, v)
		}
		if err != nil || out.Len() == 0 || bytes.Equal(input, out.Bytes()) {
			t.Fatalf("%s Go edit produced no change: %v", key, err)
		}
		cases = append(cases, NativeEdit{key, input, out.Bytes(), string(p), invalid})
	}
	// Add a binary record to a big-endian DXT1 surface with trailing data.
	b := make([]byte, 52+8+3)
	for off, word := range map[int]uint32{0: 0x03525650, 12: 7, 24: 4, 28: 4, 32: 1, 36: 1, 40: 1, 44: 1} {
		binary.BigEndian.PutUint32(b[off:], word)
	}
	copy(b[52:], "12345678end")
	add("pvr", b, []texture.PVRChange{{Op: metadata.Set, FourCC: 0xfedcba98, Key: 0xffffffff, Data: []byte{0, 0xfe, 255}}}, `[{"op":"remove","fourCC":1,"key":7,"data":"AQ=="}]`)
	add("iff", read("iff/ilbm_ham8_aga_gradient.iff"), iff.PalettePatch{ColorRegisters: []metadata.ColorRegister{{Index: 1, Value: 0xc2a401}}}, `{"palette":["#00000000"]}`)
	add("degas", read("degas/TITEL.PI1"), retro.AtariPatch{ColorRegisters: []metadata.ColorRegister{{Index: 15, Value: 0x123}}}, `{"colorRegisters":[{"index":16,"value":7}]}`)
	neo := make([]byte, 32128)
	neo[3] = 1
	add("neochrome", neo, retro.AtariPatch{Palette: []string{"#000000ff", "#24486dff", "#91b6daff", "#ffffffff"}}, `{"palette":["#000000ff"]}`)
	add("artstudio", bytes.Repeat([]byte{0x36}, 9003), retro.ScreenPatch{LoadAddress: new(uint16(0x2000)), BorderColor: new(uint8(7))}, `{"borderColor":16}`)
	doodle := make([]byte, 9218)
	doodle[1] = 0x5c
	add("doodle", doodle, retro.ScreenPatch{Screen: []retro.ScreenCell{{Index: 0, Value: 0x67}}}, `{"screen":[{"index":1000,"value":7}]}`)
	add("koala", read("koala/rabenauge.koa"), retro.ScreenPatch{ColorRAM: []retro.ScreenCell{{Index: 999, Value: 6}}, BackgroundColor: new(uint8(0))}, `{"colorRAM":[{"index":0,"value":16}]}`)
	add("zxspectrum-scr", make([]byte, 6912), retro.ScreenPatch{Attributes: []retro.ScreenCell{{Index: 767, Value: 0xff}}}, `{"attributes":[{"index":768,"value":1}]}`)
	return cases
}
