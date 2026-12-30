package retro_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"io"
	"testing"

	"github.com/rabenauge/picsetgo/formats/koala"
	"github.com/rabenauge/picsetgo/formats/zxspectrum"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/retro"
)

func editScreen(t *testing.T, format string, raw []byte, p retro.ScreenPatch) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := retro.RewriteScreen(t.Context(), format, bytes.NewReader(raw), &out, p); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestScreenHiResLayouts(t *testing.T) {
	for _, size := range []int{9000, 9001, 9002, 9003, 9009, 9218} {
		format, start := "artstudio", 8000
		raw := bytes.Repeat([]byte{0x36}, size)
		p := retro.ScreenPatch{Screen: []retro.ScreenCell{{Index: 0, Value: 0x21}, {Index: 999, Value: 0}}}
		if size >= 9002 {
			start += 2
			raw[0], raw[1] = 0, 0x20
			p.LoadAddress = new(uint16(0x4321))
		}
		if size == 9009 {
			p.LoadAddress = new(uint16(0x2000))
		}
		if size == 9218 {
			format, start = "doodle", 2
			raw[1] = 0x5c
			p.LoadAddress = new(uint16(0x5c00))
		}
		if size == 9001 || size == 9003 {
			p.BorderColor = new(uint8(0))
		}
		want := bytes.Clone(raw)
		if p.LoadAddress != nil {
			binary.LittleEndian.PutUint16(want, *p.LoadAddress)
		}
		if p.BorderColor != nil {
			want[size-1] = 0x30
		}
		want[start], want[start+999] = 0x21, 0
		got := editScreen(t, format, raw, p)
		if !bytes.Equal(got, want) {
			t.Fatalf("unexpected edits in %d bytes", size)
		}
		m, err := (retro.Adapter{Format: format}).Read(t.Context(), bytes.NewReader(got))
		if err != nil {
			t.Fatal(err)
		}
		if p.LoadAddress != nil && *m.Retro.LoadAddress != uint32(*p.LoadAddress) || p.BorderColor != nil && *m.Retro.BorderColor != 0 {
			t.Fatal(m.Retro)
		}
	}
}

func TestScreenKoala(t *testing.T) {
	for _, off := range []int{0, 2} {
		raw := bytes.Repeat([]byte{0xab}, 10001+off)
		raw[off] = 0x1b // All four pixel values.
		p := retro.ScreenPatch{BackgroundColor: new(uint8(0)), Screen: []retro.ScreenCell{{Index: 0, Value: 0x12}}, ColorRAM: []retro.ScreenCell{{Index: 0, Value: 3}, {Index: 999, Value: 0}}}
		if off == 2 {
			raw[0], raw[1] = 0, 0x60
			p.LoadAddress = new(uint16(0x6001))
		}
		want := bytes.Clone(raw)
		if off == 2 {
			want[0] = 1
		}
		want[off+8000], want[off+9000], want[off+9999], want[off+10000] = 0x12, 0xa3, 0xa0, 0xa0
		got := editScreen(t, "koala", raw, p)
		if !bytes.Equal(got, want) {
			t.Fatal("Koala bitmap or high nibbles changed")
		}
		img, err := (koala.Decoder{}).Decode(got)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(img.Image.(*image.Paletted).Pix[:8], []byte{0, 0, 1, 1, 2, 2, 3, 3}) {
			t.Fatal("wrong Koala color codes")
		}
	}
}

func TestScreenZXFlash(t *testing.T) {
	raw := make([]byte, 6912)
	raw[0] = 0x80
	p := retro.ScreenPatch{Attributes: []retro.ScreenCell{{Index: 0, Value: 0xca}, {Index: 767, Value: 0x3f}}}
	got := editScreen(t, "zxspectrum-scr", raw, p)
	raw[6144], raw[6911] = 0xca, 0x3f
	if !bytes.Equal(got, raw) {
		t.Fatal("unexpected SCR edits")
	}
	img, err := (zxspectrum.Decoder{}).Decode(got)
	if err != nil {
		t.Fatal(err)
	}
	if len(img.Frames) != 2 || img.Frames[0].Image.(*image.Paletted).Pix[0] != 10 || img.Frames[1].Image.(*image.Paletted).Pix[0] != 9 {
		t.Fatal("ZX attribute did not enable FLASH")
	}
}

func TestRejectScreenPatch(t *testing.T) {
	cell := []retro.ScreenCell{{Index: 0, Value: 0}}
	for _, tc := range []struct {
		format string
		size   int
		patch  retro.ScreenPatch
	}{
		{"koala", 10001, retro.ScreenPatch{}},
		{"koala", 10001, retro.ScreenPatch{LoadAddress: new(uint16(0))}},
		{"koala", 10003, retro.ScreenPatch{ColorRAM: []retro.ScreenCell{{Value: 16}}}},
		{"koala", 10003, retro.ScreenPatch{BackgroundColor: new(uint8(16))}},
		{"koala", 10003, retro.ScreenPatch{Screen: cell, Attributes: cell}},
		{"koala", 10003, retro.ScreenPatch{Screen: append(cell, cell...)}},
		{"koala", 10001, retro.ScreenPatch{Screen: []retro.ScreenCell{{Index: 1000}}}},
		{"doodle", 9218, retro.ScreenPatch{LoadAddress: new(uint16(0x2000))}},
		{"artstudio", 9009, retro.ScreenPatch{LoadAddress: new(uint16(0x5c00))}},
		{"artstudio", 9009, retro.ScreenPatch{BorderColor: new(uint8(1))}},
		{"artstudio", 9000, retro.ScreenPatch{ColorRAM: cell}},
		{"artstudio", 9001, retro.ScreenPatch{BorderColor: new(uint8(16))}},
		{"zxspectrum-scr", 6912, retro.ScreenPatch{Attributes: []retro.ScreenCell{{Index: 768}}}},
		{"zxspectrum-scr", 6912, retro.ScreenPatch{Screen: cell}},
		{"zxspectrum-scr", 6912, retro.ScreenPatch{LoadAddress: new(uint16(0))}},
	} {
		raw := make([]byte, tc.size)
		if tc.size == 9218 {
			raw[1] = 0x5c
		}
		if tc.size == 9009 {
			raw[1] = 0x20
		}
		var out bytes.Buffer
		if err := retro.RewriteScreen(t.Context(), tc.format, bytes.NewReader(raw), &out, tc.patch); !errors.Is(err, metadata.ErrInvalidPatch) || out.Len() != 0 {
			t.Fatalf("patch %+v: %v, %d bytes", tc.patch, err, out.Len())
		}
	}
}

func TestScreenPatchJSON(t *testing.T) {
	var p retro.ScreenPatch
	if err := json.Unmarshal([]byte(`{"screen":[{"index":0,"value":0}],"backgroundColor":0}`), &p); err != nil || len(p.Screen) != 1 || p.Screen[0] != (retro.ScreenCell{}) || p.BackgroundColor == nil || *p.BackgroundColor != 0 {
		t.Fatal(p, err)
	}
	for _, bad := range []string{`{"attributes":[{"index":0}]}`, `{"screen":[{"value":0}]}`, `{"colorRAM":[{"index":0,"value":256}]}`, `{"screen":[null]}`} {
		if err := json.Unmarshal([]byte(bad), &p); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}

func TestScreenInputLimits(t *testing.T) {
	p := retro.ScreenPatch{Screen: []retro.ScreenCell{{Index: 1}}}
	src := bytes.NewReader(make([]byte, 20000))
	if err := retro.RewriteScreen(t.Context(), "koala", src, io.Discard, p); !errors.Is(err, metadata.ErrUnsupported) || src.Len() < 9996 {
		t.Fatalf("oversized input, %v, unread %d", err, src.Len())
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := retro.RewriteScreen(ctx, "koala", bytes.NewReader(make([]byte, 10001)), io.Discard, p); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
