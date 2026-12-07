package dds

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"image/color"
	"testing"
)

func TestLegacyDXT5Swizzles(t *testing.T) {
	// Stored RGBA are 255, 85, 123 and 63. Keep all four distinct.
	block := buildDXT5Block(0xfaaf, 0, [16]uint8{}, 63, 0, [16]uint8{})
	for _, tc := range []struct {
		tag  string
		want color.NRGBA
	}{
		{"xGBR", color.NRGBA{63, 85, 123, 255}}, {"RXGB", color.NRGBA{63, 85, 123, 255}},
		{"RxBG", color.NRGBA{255, 63, 123, 255}}, {"GRXB", color.NRGBA{255, 63, 123, 255}},
		{"RBxG", color.NRGBA{255, 63, 85, 255}},
		{"xRBG", color.NRGBA{85, 63, 123, 255}}, {"GXRB", color.NRGBA{85, 63, 123, 255}},
		{"RGxB", color.NRGBA{255, 85, 63, 255}}, {"BRGX", color.NRGBA{255, 85, 63, 255}},
		{"xGxR", color.NRGBA{63, 85, 0, 255}}, {"A2D5", color.NRGBA{63, 85, 0, 255}},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			for _, primary := range []bool{true, false} {
				data := buildAlphaDDS("DXT5", 4, 4, append(make([]byte, 16), block...))
				binary.LittleEndian.PutUint32(data[28:], 2)
				if primary {
					copy(data[84:88], tc.tag)
				} else {
					copy(data[88:92], tc.tag)
				}
				img, err := DecodeMipLevel(bytes.NewBuffer(data), 1)
				if err != nil {
					t.Fatal(err)
				}
				if got := img.At(1, 1); got != tc.want || img.Meta["fourCC"] != tc.tag {
					t.Fatalf("primary=%v pixel=%v meta=%v, want %v", primary, got, img.Meta, tc.want)
				}
			}
		})
	}
}

func TestLegacyBCFourCC(t *testing.T) {
	for _, tc := range []struct {
		tag, block string
		want       color.NRGBA
	}{
		{"A2XY", "d2500800000000002d0d080000000000", color.NRGBA{210, 45, 0, 255}},
		{"BC7L", "40833e917513007f1132547698badcfe", color.NRGBA{12, 18, 220, 0}},
		{"BC7\x00", "40833e917513007f1132547698badcfe", color.NRGBA{12, 18, 220, 0}},
	} {
		block, err := hex.DecodeString(tc.block)
		if err != nil {
			t.Fatal(err)
		}
		data := buildAlphaDDS(tc.tag, 3, 2, block)
		img, err := (Decoder{}).Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if got := img.At(0, 0); got != tc.want {
			t.Errorf("%q pixel=%v want %v", tc.tag, got, tc.want)
		}
		if _, err := (Decoder{}).Decode(data[:len(data)-1]); err == nil {
			t.Fatalf("%q accepted truncated block", tc.tag)
		}
	}
	block, err := hex.DecodeString("038000c0fb5f427c1132547698badcfe")
	if err != nil {
		t.Fatal(err)
	}
	data := buildAlphaDDS("BC6H", 4, 4, block)
	cfg, err := DecodeConfig(bytes.NewReader(data[:128]))
	if err != nil || cfg.ColorModel != color.NRGBA64Model {
		t.Fatalf("config %v %v", cfg, err)
	}
	img, err := DecodeMipLevel(bytes.NewReader(data), 0)
	if err != nil {
		t.Fatal(err)
	}
	f, ok := img.Image.(*FloatImage)
	if !ok || [3]uint16(f.Pix) != ([3]uint16{0, 0x002e, 0x3a2f}) {
		t.Fatalf("unexpected native BC6H samples %v", img.Image)
	}
}
