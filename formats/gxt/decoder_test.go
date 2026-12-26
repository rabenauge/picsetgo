package gxt

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"testing"

	native "github.com/rabenauge/picsetgo/internal/gxt"
	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func single(layout, id uint32, w, h int, b []byte) []byte {
	data := make([]byte, 64+len(b))
	copy(data, Magic)
	o := binary.LittleEndian
	for i, v := range []uint32{native.Version, 1, 64, uint32(len(b)), 0, 0, 0, 64, uint32(len(b)), 0xffffffff, 0, layout, id, uint32(w | h<<16), 1} {
		o.PutUint32(data[4+i*4:], v)
	}
	copy(data[64:], b)
	return data
}

func TestDirectPixels(t *testing.T) {
	for _, tc := range []struct {
		id uint32
		b  []byte
		c  color.NRGBA
	}{
		{0x00005000, []byte{145}, color.NRGBA{145, 145, 145, 255}},
		{0x00007000, []byte{30}, color.NRGBA{255, 255, 255, 30}},
		{0x02001000, []byte{0x34, 0x12}, color.NRGBA{34, 51, 68, 17}},
		{0x04000000, []byte{31, 128}, color.NRGBA{255, 0, 0, 255}},
		{0x04002000, []byte{0x3e, 0}, color.NRGBA{0, 0, 255, 0}},
		{0x05001000, []byte{0, 248}, color.NRGBA{255, 0, 0, 255}},
		{0x07002000, []byte{128, 64}, color.NRGBA{128, 128, 128, 64}},
		{0x0c000000, []byte{1, 2, 3, 4}, color.NRGBA{1, 2, 3, 4}},
		{0x0c001000, []byte{1, 2, 3, 4}, color.NRGBA{3, 2, 1, 4}},
		{0x0c002000, []byte{1, 2, 3, 4}, color.NRGBA{4, 3, 2, 1}},
		{0x0c003000, []byte{1, 2, 3, 4}, color.NRGBA{2, 3, 4, 1}},
		{0x0c004000, []byte{1, 2, 3, 4}, color.NRGBA{1, 2, 3, 255}},
		{0x98001000, []byte{1, 2, 3}, color.NRGBA{3, 2, 1, 255}},
	} {
		img, err := Decode(bytes.NewReader(single(native.Linear, tc.id, 1, 1, tc.b)))
		if err != nil || img.At(0, 0) != tc.c {
			t.Errorf("%#x: %v %v", tc.id, img, err)
		}
	}
}

func TestLayout(t *testing.T) {
	for _, tc := range []struct {
		layout                            uint32
		width, height, size, x, y, offset int
	}{
		{native.Linear, 3, 2, 6, 2, 1, 5},
		{native.Linear, 3, 2, 16, 2, 1, 10},
		{native.Strided, 3, 2, 24, 2, 1, 14},
		{native.Swizzled, 8, 2, 16, 6, 1, 13},
		{native.Arbitrary, 5, 3, 32, 4, 2, 20},
		{native.Tiled, 33, 3, 2048, 32, 2, 1088},
	} {
		b := make([]byte, tc.size)
		b[tc.offset] = 70
		got, err := Decode(bytes.NewBuffer(single(tc.layout, 0x5000, tc.width, tc.height, b)))
		if err != nil || got.At(tc.x, tc.y) != (color.NRGBA{70, 70, 70, 255}) {
			t.Error(tc, err)
		}
	}
}

func TestCompressed(t *testing.T) {
	for _, tc := range []struct {
		id    uint32
		size  int
		first color.NRGBA
	}{
		{0x84000000, 8, color.NRGBA{2, 2, 2, 255}},
		{0x85000000, 8, color.NRGBA{0, 0, 0, 255}},
		{0x86000000, 16, color.NRGBA{}},
		{0x87000000, 16, color.NRGBA{}},
		{0x88005000, 8, color.NRGBA{0, 0, 0, 255}},
		{0x89005000, 8, color.NRGBA{128, 128, 128, 255}},
		{0x8a000000, 16, color.NRGBA{0, 0, 0, 255}},
		{0x8b000000, 16, color.NRGBA{128, 128, 0, 255}},
		{0x80004000, 32, color.NRGBA{0, 0, 0, 255}},
		{0x81000000, 32, color.NRGBA{}},
		{0x82000000, 8, color.NRGBA{}},
		{0x83000000, 8, color.NRGBA{}},
	} {
		b := single(native.Swizzled, tc.id, 4, 4, make([]byte, tc.size))
		img, err := Decode(bytes.NewReader(b))
		if err != nil {
			t.Errorf("%#x: %v", tc.id, err)
			continue
		}
		if got := img.At(0, 0); got != tc.first {
			t.Errorf("%#x: %v want %v", tc.id, got, tc.first)
		}
	}
}

type watched struct {
	*bytes.Reader
	reads int
}

func (r *watched) ReadAt(p []byte, off int64) (int, error) {
	r.reads += len(p)
	return r.Reader.ReadAt(p, off)
}

func TestSparseRead(t *testing.T) {
	r := &watched{Reader: bytes.NewReader(testfixture.GXT())}
	if _, err := DecodeTexture(r, 2, 2); err != nil || r.reads != 32+32+8 {
		t.Fatal(err, r.reads)
	}
}

func TestPaddedMips(t *testing.T) {
	// 5x3 uses an 8x4 footprint. Level one is 2x1 within 4x2.
	for _, layout := range []uint32{native.Arbitrary, native.Linear} {
		size := 40
		if layout == native.Linear {
			size = 48
		}
		b := single(layout, 0x5000, 5, 3, make([]byte, size))
		b[60] = 2
		b[64+32] = 123
		img, err := DecodeTexture(bytes.NewReader(b), 0, 1)
		if err != nil || img.At(0, 0) != (color.NRGBA{123, 123, 123, 255}) {
			t.Errorf("%#x: %v %v", layout, img, err)
		}
	}
}

func TestStridedRGB(t *testing.T) {
	b := single(native.Strided, 0x98000000, 2, 2, []byte{1, 2, 3, 4, 5, 6, 0, 0, 7, 8, 9, 10, 11, 12, 0, 0})
	r := &watched{Reader: bytes.NewReader(b)}
	img, err := DecodeTexture(r, 0, 0)
	if err != nil || img.At(1, 1) != (color.NRGBA{10, 11, 12, 255}) || r.reads != 64+12 {
		t.Fatal(img, err, r.reads)
	}
}
