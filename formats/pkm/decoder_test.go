package pkm

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"testing"
)

func sample(version string, id uint16, size int) []byte {
	b := make([]byte, 16+size)
	copy(b, "PKM "+version)
	for i, v := range []uint16{id, 8, 4, 5, 3} {
		binary.BigEndian.PutUint16(b[6+2*i:], v)
	}
	return b
}

func TestPKM(t *testing.T) {
	for _, tc := range []struct {
		version string
		id      uint16
		size    int
		codec   string
	}{
		{"10", 0, 16, "ETC1"}, {"20", 0, 16, "ETC1"}, {"20", 1, 16, "ETC2_RGB"}, {"20", 3, 32, "ETC2_RGBA"}, {"20", 4, 16, "ETC2_RGB_A1"},
		{"20", 5, 16, "EAC_R11"}, {"20", 6, 32, "EAC_RG11"}, {"20", 7, 16, "EAC_R11_SNORM"}, {"20", 8, 32, "EAC_RG11_SNORM"},
		{"20", 9, 16, "ETC2_RGB"}, {"20", 10, 32, "ETC2_RGBA"}, {"20", 11, 16, "ETC2_RGB_A1"},
	} {
		b := sample(tc.version, tc.id, tc.size)
		cfg, err := DecodeConfig(bytes.NewReader(b[:16]))
		if err != nil || cfg.Width != 5 || cfg.Height != 3 {
			t.Fatalf("%v: config %v %v", tc, cfg, err)
		}
		img, err := (Decoder{}).Decode(b)
		if err != nil {
			t.Fatal(tc, err)
		}
		if img.Meta["pixelFormat"] != tc.codec || img.Meta["sRGB"] != (tc.id >= 9) {
			t.Fatal(tc, img.Meta)
		}
		if tc.id == 0 && img.At(4, 2) != (color.NRGBA{2, 2, 2, 255}) {
			t.Fatal(img.At(4, 2))
		}
		if _, err := (Decoder{}).Decode(b[:len(b)-1]); err == nil {
			t.Fatal("accepted truncated data", tc)
		}
	}
}

func TestInvalidPKM(t *testing.T) {
	for _, change := range []func([]byte){
		func(b []byte) { b[5] = '1' }, func(b []byte) { b[7] = 3; b[4] = '1' }, func(b []byte) { b[7] = 12 },
		func(b []byte) { b[9] = 12 }, func(b []byte) { b[11] = 3 }, func(b []byte) { b[13] = 0 },
	} {
		b := sample("20", 0, 16)
		change(b)
		if _, err := DecodeConfig(bytes.NewReader(b)); err == nil {
			t.Fatal("accepted invalid header", b[:16])
		}
	}
}
