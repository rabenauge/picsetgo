package ctrtexture

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"testing"
)

func TestSamples(t *testing.T) {
	for _, tc := range []struct {
		f    Format
		word uint32
		want color.NRGBA
	}{
		{RGBA8, 0x12345678, color.NRGBA{18, 52, 86, 120}},
		{RGB8, 0x123456, color.NRGBA{18, 52, 86, 255}},
		{RGBA5551, 0xf83e, color.NRGBA{255, 0, 255, 0}},
		{RGB565, 0x07ff, color.NRGBA{0, 255, 255, 255}},
		{RGBA4444, 0x1234, color.NRGBA{17, 34, 51, 68}},
		{LA8, 0x1234, color.NRGBA{18, 18, 18, 52}},
		{HILO8, 0x1234, color.NRGBA{18, 52, 0, 255}},
		{L8, 0x12, color.NRGBA{18, 18, 18, 255}},
		{A8, 0x34, color.NRGBA{255, 255, 255, 52}},
		{LA4, 0x12, color.NRGBA{17, 17, 17, 34}},
		{L4, 0x12, color.NRGBA{34, 34, 34, 255}},
		{A4, 0x12, color.NRGBA{255, 255, 255, 34}},
	} {
		b := make([]byte, tc.f.Bits()*8)
		binary.LittleEndian.PutUint32(b, tc.word)
		s := Surface{Width: 2, Height: 1, Stride: 8, Format: tc.f}
		img, err := s.Pixels(bytes.NewReader(b))
		if err != nil || img.NRGBAAt(0, 0) != tc.want {
			t.Errorf("%s: %v, %v", tc.f, img, err)
		}
		if tc.f == A4 && img.NRGBAAt(1, 0).A != 17 || tc.f == L4 && img.NRGBAAt(1, 0).R != 17 {
			t.Errorf("%s high nibble", tc.f)
		}
	}
}

func TestETC1TileOrder(t *testing.T) {
	b := make([]byte, 32)
	for i := range 4 {
		b[8*i+7] = 0x11 * byte(i)
	}
	s := Surface{Width: 7, Height: 5, Stride: 8, Format: ETC1}
	img, err := s.Pixels(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	for i := range 4 {
		want := color.NRGBA{17*byte(i) + 2, 2, 2, 255}
		if got := img.NRGBAAt(4*(i%2), 4*(i/2)); got != want {
			t.Errorf("block %d: %v", i, got)
		}
	}
}

func TestPaddedTileRows(t *testing.T) {
	for _, stride := range []int{24, 32} {
		b := make([]byte, stride*16)
		b[stride*8] = 123
		tex := Texture{Width: 17, Height: 9, Levels: 1, Format: L8, Size: int64(len(b))}
		s, err := tex.Level(0)
		if err != nil || s.Stride != stride {
			t.Fatal(s, err)
		}
		img, err := s.Pixels(bytes.NewReader(b))
		if err != nil || img.NRGBAAt(0, 8).R != 123 {
			t.Fatal(img, err)
		}
	}
}
