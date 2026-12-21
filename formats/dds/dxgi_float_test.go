package dds

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image/color"
	"math"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func floatWords(values ...float32) []byte {
	var p []byte
	for _, v := range values {
		p = binary.LittleEndian.AppendUint32(p, math.Float32bits(v))
	}
	return p
}

func halfWords(bits ...uint16) []byte {
	var p []byte
	for _, b := range bits {
		p = binary.LittleEndian.AppendUint16(p, b)
	}
	return p
}

func TestDXGIFloatNativeChannels(t *testing.T) {
	for _, tc := range []struct {
		id   uint32
		raw  []byte
		want [4]float32
	}{
		{2, floatWords(0x1p-149, -5, 9, 0.125), [4]float32{0x1p-149, -5, 9, 0.125}},
		{6, floatWords(2, -3, 4), [4]float32{2, -3, 4, 1}},
		{10, halfWords(0x4000, 0x0001, 0xc200, 0x3800), [4]float32{2, 0x1p-24, -3, 0.5}},
		{16, floatWords(1.0001, 3), [4]float32{1.0001, 3, 0, 1}},
		{26, binary.LittleEndian.AppendUint32(nil, 1|(16*64+32)<<11|(15*32+16)<<22), [4]float32{0x1p-20, 3, 1.5, 1}},
		{34, halfWords(0x3c00, 0x3800), [4]float32{1, 0.5, 0, 1}},
		{41, floatWords(-2.12345), [4]float32{-2.12345, 0, 0, 1}},
		{54, halfWords(0xc000), [4]float32{-2, 0, 0, 1}},
		{67, binary.LittleEndian.AppendUint32(nil, 128|256<<9|511<<18|17<<27), [4]float32{1, 2, 511.0 / 128, 1}},
	} {
		t.Run(fmt.Sprint(tc.id), func(t *testing.T) {
			data := buildDX10DDS(1, 1, tc.id, 1, tc.raw)
			binary.LittleEndian.PutUint32(data[20:], uint32(len(tc.raw)))
			if n := len(tc.raw); n > 8 {
				if _, err := picsetgo.DecodeWithLimits(data, picsetgo.DecodeLimits{MaxDecodedBytes: n - 1}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
					t.Errorf("native float storage %d: %v", n, err)
				}
				if _, err := picsetgo.DecodeWithLimits(data, picsetgo.DecodeLimits{MaxDecodedBytes: n}); err != nil {
					t.Fatal(err)
				}
			}
			cfg, err := DecodeConfig(bytes.NewReader(data[:148]))
			if err != nil || cfg.ColorModel != color.NRGBA64Model {
				t.Fatalf("config %v, error %v", cfg, err)
			}
			img, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			p := img.Image.(*DXGIFloatImage)
			clear(data[148:])
			r, g, b, a := p.RGBAFloat32At(0, 0)
			if got := [4]float32{r, g, b, a}; got != tc.want {
				t.Errorf("sample %v, want %v", got, tc.want)
			}
			if r, g, b, a := p.RGBAFloat32At(-1, 0); r != 0 || g != 0 || b != 0 || a != 0 {
				t.Errorf("out of bounds sample %g %g %g %g", r, g, b, a)
			}
		})
	}
}

func TestDXGIFloatAlphaModes(t *testing.T) {
	for _, tc := range []struct {
		mode                        uint32
		straight, associated, alpha float32
		preview                     color.NRGBA64
	}{
		{0, 1, 0.5, 0.5, color.NRGBA64{R: 34906, G: 65013, A: 32768}},
		{1, 1, 0.5, 0.5, color.NRGBA64{R: 34906, G: 65013, A: 32768}},
		{2, 1, 0.5, 0.5, color.NRGBA64{R: 34906, G: 65013, A: 32768}},
		{3, 1, 1, 1, color.NRGBA64{R: 34906, G: 65013, A: 65535}},
	} {
		t.Run(fmt.Sprint(tc.mode), func(t *testing.T) {
			raw := floatWords(1, 4, 0, 0.5)
			if tc.mode == 2 {
				raw = floatWords(0.5, 2, 0, 0.5)
			}
			data := buildDX10DDS(1, 1, 2, tc.mode, raw)
			binary.LittleEndian.PutUint32(data[20:], 16)
			img, err := DecodeMipLevel(bytes.NewBuffer(data), 0)
			if err != nil {
				t.Fatal(err)
			}
			p := img.Image.(*DXGIFloatImage)
			if r, _, _, a := p.RGBAFloat32At(0, 0); r != tc.straight || a != tc.alpha {
				t.Errorf("straight R %g, A %g", r, a)
			}
			if r, _, _, a := p.PremultipliedRGBAFloat32At(0, 0); r != tc.associated || a != tc.alpha {
				t.Errorf("associated R %g, A %g", r, a)
			}
			if got := p.At(0, 0); got != tc.preview {
				t.Errorf("preview %v, want %v", got, tc.preview)
			}
		})
	}
}

func TestDXGIFloatPackedExtremes(t *testing.T) {
	for _, tc := range []struct {
		id, word uint32
		bits     [3]uint32
	}{
		{26, 0x7c0 | 0x7c1<<11 | 1<<22, [3]uint32{0x7f800000, 0x7f820000, math.Float32bits(0x1p-19)}},
		{67, 1 | 2<<9 | 511<<18, [3]uint32{math.Float32bits(0x1p-24), math.Float32bits(0x1p-23), math.Float32bits(511 * 0x1p-24)}},
		{67, 0xffffffff, [3]uint32{math.Float32bits(65408), math.Float32bits(65408), math.Float32bits(65408)}},
	} {
		data := buildDX10DDS(1, 1, tc.id, 0, binary.LittleEndian.AppendUint32(nil, tc.word))
		binary.LittleEndian.PutUint32(data[20:], 4)
		img, err := (Decoder{}).Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		r, g, b, _ := img.Image.(*DXGIFloatImage).RGBAFloat32At(0, 0)
		if bits := [3]uint32{math.Float32bits(r), math.Float32bits(g), math.Float32bits(b)}; bits != tc.bits {
			t.Errorf("format %d, word %#x: got %#x, want %#x", tc.id, tc.word, bits, tc.bits)
		}
	}
}

func TestDXGIFloatPremultipliedZeroAlpha(t *testing.T) {
	raw := halfWords(0xbc00, 0x7c00, 0x0001, 0x8000)
	img, err := (Decoder{}).Decode(buildDX10DDS(1, 1, 10, 2, raw))
	if err != nil {
		t.Fatal(err)
	}
	p := img.Image.(*DXGIFloatImage)
	r, g, b, a := p.PremultipliedRGBAFloat32At(0, 0)
	if r != -1 || !math.IsInf(float64(g), 1) || b != 0x1p-24 || math.Float32bits(a) != 1<<31 {
		t.Errorf("associated samples %g %g %g %g", r, g, b, a)
	}
	r, g, b, a = p.RGBAFloat32At(0, 0)
	if r != 0 || g != 0 || b != 0 || math.Float32bits(a) != 1<<31 {
		t.Errorf("straight samples %g %g %g %g", r, g, b, a)
	}
	if got := p.At(0, 0); got != (color.NRGBA64{}) {
		t.Errorf("preview %v, want transparent black", got)
	}
}
