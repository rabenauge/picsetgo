package sgi

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"os"
	"testing"
)

func TestExternalRGBA(t *testing.T) {
	want := []color.NRGBA{{1, 2, 3, 4}, {12, 17, 29, 100}, {240, 230, 220, 210}, {200, 30, 10, 90}, {0, 128, 255, 255}, {3, 7, 9, 0}}
	for _, name := range []string{"pillow.sgi", "imagemagick-rle.sgi"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := DecodeConfig(bytes.NewReader(data[:512]))
		if err != nil || cfg.Width != 3 || cfg.Height != 2 {
			t.Fatalf("%s config %v %v", name, cfg, err)
		}
		img, err := Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		for i, c := range want {
			if got := img.At(i%3, i/3); got != c {
				t.Errorf("%s pixel %d = %v, want %v", name, i, got, c)
			}
		}
	}
}

func header(storage, bpc, dim, w, h, z int) []byte {
	b := make([]byte, 512)
	copy(b, []byte{1, 218, byte(storage), byte(bpc)})
	for i, n := range []int{dim, w, h, z} {
		binary.BigEndian.PutUint16(b[4+2*i:], uint16(n))
	}
	return b
}

func TestSingleChannelAndGrayAlphaPrecision(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
		want color.Color
	}{
		{"one-dimensional", append(header(0, 1, 1, 1, 1, 1), 123), color.Gray{123}},
		{"gray16", append(header(0, 2, 2, 1, 1, 1), 0x12, 0x34), color.Gray16{0x1234}},
		{"gray-alpha", append(header(0, 1, 3, 1, 1, 2), 23, 47), color.NRGBA{23, 23, 23, 47}},
		{"rgb16", append(header(0, 2, 3, 1, 1, 3), 0x12, 0x34, 0x56, 0x78, 0x9a, 0xbc), color.NRGBA64{0x1234, 0x5678, 0x9abc, 65535}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img, err := (Decoder{}).Decode(tc.data)
			if err != nil {
				t.Fatal(err)
			}
			if got := img.At(0, 0); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestSharedBigEndianRLERows(t *testing.T) {
	b := header(1, 2, 3, 3, 1, 2)
	// Both channels point to one row, mixing a two-pixel run and a literal.
	for _, n := range []uint32{528, 528, 10, 10} {
		b = binary.BigEndian.AppendUint32(b, n)
	}
	for _, n := range []uint16{2, 0xfedc, 0x81, 0x1234, 0} {
		b = binary.BigEndian.AppendUint16(b, n)
	}
	img, err := (Decoder{}).Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range []uint16{0xfedc, 0xfedc, 0x1234} {
		if got := img.At(i, 0); got != (color.NRGBA64{v, v, v, v}) {
			t.Errorf("pixel %d = %v", i, got)
		}
	}
}

func TestMalformed(t *testing.T) {
	row := func(off, n uint32, encoded ...byte) []byte {
		b := header(1, 1, 2, 2, 1, 1)
		b = binary.BigEndian.AppendUint32(b, off)
		b = binary.BigEndian.AppendUint32(b, n)
		return append(b, encoded...)
	}
	for _, b := range [][]byte{header(0, 1, 2, 2, 1, 1), header(0, 1, 2, 65535, 65535, 1), header(0, 1, 3, 1, 1, 5), header(1, 1, 2, 2, 1, 1), row(4, 3, 2, 6, 0), row(0xffffffff, 3, 2, 6, 0), row(520, 5, 2, 6, 0), row(520, 3, 3, 6, 0), row(520, 2, 2, 6), row(520, 3, 1, 6, 0), row(520, 2, 0x82, 6)} {
		if img, err := (Decoder{}).Decode(b); err == nil || img != nil {
			t.Errorf("accepted malformed file of %d bytes", len(b))
		}
	}
}
