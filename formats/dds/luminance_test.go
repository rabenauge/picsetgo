package dds

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"io"
	"testing"
)

func TestLegacyChannelFormats(t *testing.T) {
	for _, tc := range []struct {
		name              string
		flags, bits, l, a uint32
		pixels            []byte
		model             color.Model
		want              color.Color
	}{
		{"L8", 0x20000, 8, 255, 0, []byte{42}, color.GrayModel, color.Gray{Y: 42}},
		{"L16", 0x20000, 16, 65535, 0, []byte{0xcd, 0xab}, color.Gray16Model, color.Gray16{Y: 0xabcd}},
		{"A4L4", 0x20001, 8, 15, 240, []byte{0xa3}, color.NRGBAModel, color.NRGBA{51, 51, 51, 170}},
		{"A8L8", 0x20001, 16, 255, 0xff00, []byte{13, 72}, color.NRGBAModel, color.NRGBA{13, 13, 13, 72}},
		{"A8", 2, 8, 0, 255, []byte{72}, color.NRGBAModel, color.NRGBA{A: 72}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Padded two-row base level followed by one packed 1x1 mip.
			data := buildDDS(2, 2, tc.bits, tc.l, 0, 0, tc.a, append(make([]byte, 16), tc.pixels...))
			for offset, value := range map[int]uint32{8: 8, 20: 8, 28: 2, 80: tc.flags} {
				binary.LittleEndian.PutUint32(data[offset:], value)
			}
			cfg, err := DecodeConfig(bytes.NewReader(data[:128]))
			if err != nil || cfg.ColorModel != tc.model {
				t.Fatalf("config=%+v err=%v", cfg, err)
			}
			for _, r := range []io.Reader{bytes.NewReader(data), struct{ io.Reader }{bytes.NewReader(data)}} {
				img, err := DecodeMipLevel(r, 1)
				if err != nil {
					t.Fatal(err)
				}
				if got := img.At(0, 0); got != tc.want || img.Meta["pixelFormat"] != tc.name {
					t.Fatalf("sample=%v meta=%v, want %v", got, img.Meta, tc.want)
				}
			}
			if _, err := (Decoder{}).DecodeMipLevel(data[:len(data)-1], 1); err == nil {
				t.Fatal("truncated mip accepted")
			}
		})
	}
}

func TestRejectInvalidLegacyChannelMasks(t *testing.T) {
	for _, tc := range []struct{ flags, depth, l, a uint32 }{
		{0x20001, 16, 0xff, 0xff}, {0x20001, 8, 0xff, 0}, {2, 8, 0, 0x100}, {0x20000, 8, 0xffff, 0},
	} {
		data := buildDDS(1, 1, tc.depth, tc.l, 0, 0, tc.a, make([]byte, 4))
		binary.LittleEndian.PutUint32(data[80:], tc.flags)
		if _, err := DecodeConfig(bytes.NewReader(data)); err == nil {
			t.Errorf("accepted %+v", tc)
		}
	}
}

func TestPillowLegacyLuminanceHeaders(t *testing.T) {
	// Pillow 11.1 writes standard L/LA samples with RGBA-sized masks.
	for _, tc := range []struct {
		flags, bits, rgb, a uint32
		pixels              []byte
		want                color.Color
	}{
		{0x20000, 8, 0xff000000, 0, []byte{123}, color.Gray{Y: 123}},
		{0x20001, 16, 0xff, 0xff000000, []byte{57, 89}, color.NRGBA{57, 57, 57, 89}},
	} {
		data := buildDDS(1, 1, tc.bits, tc.rgb, tc.rgb, tc.rgb, tc.a, tc.pixels)
		binary.LittleEndian.PutUint32(data[80:], tc.flags)
		img, err := (Decoder{}).Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if got := img.At(0, 0); got != tc.want {
			t.Errorf("sample=%v, want %v", got, tc.want)
		}
	}
}
