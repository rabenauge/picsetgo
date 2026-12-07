package bti

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func baseFixture() []byte {
	// Two RGBA8 levels. Each occupies one 4×4 tile of separate AR and GB pairs.
	b := make([]byte, 32+2*64)
	b[0], b[3], b[5] = 6, 3, 2
	b[16], b[20], b[21], b[23], b[24] = 1, 5, 1, 8, 2
	binary.BigEndian.PutUint32(b[28:], 32)
	b[32], b[33], b[64], b[65] = 0x80, 0x20, 0x40, 0xe0
	b[96], b[97] = 0xff, 0xff
	return b
}

func TestBaseImageAndConfig(t *testing.T) {
	b := baseFixture()
	cfg, err := DecodeConfig(bytes.NewReader(b[:32]))
	if err != nil || cfg.Width != 3 || cfg.Height != 2 || cfg.ColorModel != color.NRGBAModel {
		t.Fatalf("config = %+v, %v", cfg, err)
	}
	for _, reader := range []bool{false, true} {
		var img *picsetgo.Image
		if reader {
			img, err = picsetgo.DecodeReader(bytes.NewReader(b))
		} else {
			img, err = picsetgo.Decode(b)
		}
		if err != nil {
			t.Fatal(err)
		}
		if img.Format != "bti" || img.Meta["pixelFormat"] != "RGBA8" || img.Meta["mipmapCount"] != 2 ||
			img.At(0, 0) != (color.NRGBA{R: 0x20, G: 0x40, B: 0xe0, A: 0x80}) {
			t.Fatalf("base image = %v, %v", img.At(0, 0), img.Meta)
		}
	}
}

func indexedFixture() []byte {
	// Palette precedes a relocated 8×8 tile. Only its first two indices are visible.
	b := make([]byte, 96)
	b[0], b[3], b[5] = 8, 2, 1
	b[8], b[9], b[11], b[15], b[24], b[31] = 1, 1, 2, 32, 1, 64
	copy(b[32:], []byte{0xf8, 0, 0, 0x1f})
	b[64] = 0x10
	return b
}

func TestIndexedTextureOffsets(t *testing.T) {
	for _, paletteFirst := range []bool{true, false} {
		b := indexedFixture()
		if !paletteFirst {
			b[15], b[31] = 64, 32
			copy(b[64:], b[32:36])
			b[32] = 0x10
			b = b[:68]
		}
		img, err := Decode(bytes.NewReader(b))
		if err != nil || img.At(0, 0) != (color.NRGBA{B: 255, A: 255}) || img.At(1, 0) != (color.NRGBA{R: 255, A: 255}) {
			t.Fatalf("paletteFirst %v: %v, %v", paletteFirst, img, err)
		}
	}
}

func TestMalformedTextureLayout(t *testing.T) {
	for name, change := range map[string]func([]byte) []byte{
		"short header":       func(b []byte) []byte { return b[:31] },
		"unknown format":     func(b []byte) []byte { b[0] = 7; return b },
		"empty width":        func(b []byte) []byte { b[3] = 0; return b },
		"truncated last mip": func(b []byte) []byte { return baseFixture()[:159] },
		"excessive mips":     func(b []byte) []byte { b[24] = 30; return b },
		"header overlap":     func(b []byte) []byte { b[31] = 16; return b },
		"offset overflow":    func(b []byte) []byte { binary.BigEndian.PutUint32(b[28:], 0xfffffff0); return b },
		"palette overlap":    func(b []byte) []byte { b[15] = 64; return b },
		"truncated palette":  func(b []byte) []byte { b[15] = 96; return b },
		"undefined palette":  func(b []byte) []byte { b[9] = 3; return b },
		"palette too large":  func(b []byte) []byte { b[11] = 17; return b },
		"invalid sampler":    func(b []byte) []byte { b[6] = 200; return b },
	} {
		t.Run(name, func(t *testing.T) {
			b := change(indexedFixture())
			if (Decoder{}).MatchStructure(b) {
				t.Fatal("malformed file matched BTI structure")
			}
			if img, err := (Decoder{}).Decode(b); err == nil || img != nil {
				t.Fatalf("decoded malformed file: %v, %v", img, err)
			}
		})
	}
	b := indexedFixture()
	b[64] = 0xf0
	if _, err := (Decoder{}).Decode(b); err == nil {
		t.Fatal("accepted out-of-range palette index")
	}
	if (Decoder{}).Match(append(baseFixture(), make([]byte, 1024)...)) {
		t.Fatal("BTI header inside unrelated larger input claimed the whole file")
	}
}

func TestBTIZeroCountSingleLevel(t *testing.T) {
	b := indexedFixture()
	b[24] = 0
	if !(Decoder{}).MatchStructure(b) {
		t.Fatal("single-level image with implicit base did not match")
	}
	b[16] = 1
	if (Decoder{}).MatchStructure(b) {
		t.Fatal("accepted explicit mipmap flag with no levels")
	}
}
