package tex0

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
)

// The three TEX0 layouts are documented in BrawlCrate's BrawlLib/SSBB/Types/TEX0.cs.
// Each fixture has a larger header so a fixed 0x40 pixel offset fails.
func sample(version byte) []byte {
	// Two levels of a 3×1 RGB565 texture. The name is in an external BRRES string table.
	b := make([]byte, 0xa0)
	copy(b, "TEX0")
	b[7], b[11], b[12], b[15] = 0xa0, version, 0xff, 0xe0
	if version == 2 {
		b[0x17], b[0x1b] = 0x60, 0xb0
		b[0x21], b[0x23], b[0x27], b[0x2b] = 3, 1, 4, 2
	} else {
		b[0x13], b[0x17] = 0x60, 0xb0
		b[0x1d], b[0x1f], b[0x23], b[0x27] = 3, 1, 4, 2
	}
	copy(b[0x60:], []byte{0xf8, 0, 0x07, 0xe0, 0, 0x1f})
	return b
}

func TestBaseImage(t *testing.T) {
	for _, version := range []byte{1, 2, 3} {
		b := sample(version)
		cfg, err := DecodeConfig(bytes.NewReader(b[:64]))
		if err != nil || cfg.Width != 3 || cfg.Height != 1 || cfg.ColorModel != color.NRGBAModel {
			t.Fatalf("version %d config = %+v, %v", version, cfg, err)
		}
		img, err := picsetgo.Decode(b)
		if err != nil {
			t.Fatal(err)
		}
		if img.Format != "tex0" || img.Meta["pixelFormat"] != "RGB565" || img.Meta["mipmapCount"] != 2 {
			t.Fatalf("version %d: %+v", version, img)
		}
		for x, want := range []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 255}, {B: 255, A: 255}} {
			if got := img.At(x, 0); got != want {
				t.Errorf("version %d pixel %d = %v, want %v", version, x, got, want)
			}
		}
	}
}

func indexedSample() []byte {
	b := sample(3)
	b[0x1b], b[0x23] = 1, 8
	b[0x60], b[0x61] = 0x10, 0x10
	return b
}

func paletteSample(version byte) []byte {
	b := make([]byte, 100)
	copy(b, "PLT0")
	b[7], b[11], b[0x13] = 100, version, 96
	b[0x1b], b[0x1d] = 0, 2 // IA8 palette, two entries
	copy(b[96:], []byte{0x80, 0xdd, 0xff, 0x33})
	return b
}

func TestExternalPalette(t *testing.T) {
	b := indexedSample()
	if _, err := Decode(bytes.NewReader(b)); !errors.Is(err, ErrPaletteRequired) {
		t.Fatalf("missing palette error = %v", err)
	}
	if _, err := DecodeConfig(bytes.NewReader(b[:64])); err != nil {
		t.Fatalf("indexed header requires no palette: %v", err)
	}
	for _, version := range []byte{1, 3} {
		img, err := DecodeWithPalette(bytes.NewReader(b), bytes.NewReader(paletteSample(version)))
		if err != nil {
			t.Fatal(err)
		}
		if img.Meta["paletteEntries"] != 2 || img.Meta["paletteFormat"] != "IA8" {
			t.Fatal(img.Meta)
		}
		for x, want := range []color.NRGBA{{0x33, 0x33, 0x33, 0xff}, {0xdd, 0xdd, 0xdd, 0x80}, {0x33, 0x33, 0x33, 0xff}} {
			if got := img.At(x, 0); got != want {
				t.Errorf("PLT0 v%d pixel %d = %v, want %v", version, x, got, want)
			}
		}
	}
}

func TestMalformedTexture(t *testing.T) {
	for name, modify := range map[string]func([]byte) []byte{
		"magic":                 func(b []byte) []byte { b[0] = 0; return b },
		"short header":          func(b []byte) []byte { return b[:32] },
		"unsupported version":   func(b []byte) []byte { b[11] = 4; return b },
		"truncated last level":  func(b []byte) []byte { return b[:len(b)-1] },
		"payload outside chunk": func(b []byte) []byte { b[7] = 0x80; return b },
		"header overlap":        func(b []byte) []byte { b[0x13] = 16; return b },
		"negative offset":       func(b []byte) []byte { b[0x10] = 0xff; return b },
		"no width":              func(b []byte) []byte { b[0x1d] = 0; return b },
		"format":                func(b []byte) []byte { b[0x23] = 7; return b },
		"too many mips":         func(b []byte) []byte { b[0x27] = 50; return b },
		"zero mips":             func(b []byte) []byte { b[0x27] = 0; return b },
	} {
		t.Run(name, func(t *testing.T) {
			if img, err := Decode(bytes.NewReader(modify(sample(1)))); img != nil || err == nil {
				t.Fatalf("got %v, %v", img, err)
			}
		})
	}
}

func TestMalformedPalette(t *testing.T) {
	for name, modify := range map[string]func([]byte) []byte{
		"magic":                   func(b []byte) []byte { b[0] = 0; return b },
		"unrecognized version":    func(b []byte) []byte { b[11] = 9; return b },
		"palette format":          func(b []byte) []byte { b[0x1b] = 4; return b },
		"offset overflow":         func(b []byte) []byte { binary.BigEndian.PutUint32(b[0x10:], 0xfffffff0); return b },
		"index past end":          func(b []byte) []byte { b[0x1d] = 1; return b },
		"too many entries for C4": func(b []byte) []byte { b[0x1d], b[7] = 17, 130; return append(b, make([]byte, 30)...) },
		"entry past chunk end":    func(b []byte) []byte { b[7]--; return b },
		"short entry":             func(b []byte) []byte { return b[:len(b)-1] },
	} {
		t.Run(name, func(t *testing.T) {
			img, err := DecodeWithPalette(bytes.NewReader(indexedSample()), bytes.NewReader(modify(paletteSample(1))))
			if img != nil || err == nil || errors.Is(err, ErrPaletteRequired) {
				t.Fatalf("got %v, %v", img, err)
			}
		})
	}
}

func TestDirectTextureWithUnexpectedPalette(t *testing.T) {
	if _, err := (Decoder{}).DecodeWithPalette(sample(1), paletteSample(1)); err == nil {
		t.Fatal("direct-color TEX0 silently ignored the selected palette")
	}
}
