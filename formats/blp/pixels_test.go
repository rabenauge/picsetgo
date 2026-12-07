package blp

import (
	"bytes"
	"image/color"
	"math"
	"testing"
)

func TestRasterPaletteAlpha(t *testing.T) {
	palette := make([]byte, 256*4)
	copy(palette[255*4:], []byte{13, 57, 91, 222})
	tests := []struct {
		name       string
		depth      int
		data, want []byte
	}{
		{"opaque", 0, nil, bytes.Repeat([]byte{255}, 9)},
		{"one bit", 1, []byte{0x85, 0x01}, []byte{255, 0, 255, 0, 0, 0, 0, 255, 255}},
		{"four bits", 4, []byte{0x10, 0x32, 0x54, 0x76, 0xf8}, []byte{0, 17, 34, 51, 68, 85, 102, 119, 136}},
		{"eight bits", 8, []byte{0, 1, 2, 3, 4, 5, 6, 7, 8}, []byte{0, 1, 2, 3, 4, 5, 6, 7, 8}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := append(bytes.Repeat([]byte{255}, 9), tt.data...)
			img, err := decodeRaster("Paletted", palette, data, 3, 3, tt.depth)
			if err != nil {
				t.Fatal(err)
			}
			for i, alpha := range tt.want {
				if got, want := img.NRGBAAt(i%3, i/3), (color.NRGBA{91, 57, 13, alpha}); got != want {
					t.Errorf("pixel %d = %v, want %v", i, got, want)
				}
			}
		})
	}
}

func TestRasterBGRA(t *testing.T) {
	img, err := decodeRaster("BGRA", nil, []byte{1, 2, 3, 4, 5, 6, 7, 0}, 2, 1, 136)
	if err != nil {
		t.Fatal(err)
	}
	if want := []byte{3, 2, 1, 4, 7, 6, 5, 0}; !bytes.Equal(img.Pix, want) {
		t.Errorf("pixels = %v, want %v", img.Pix, want)
	}
}

func TestRasterBlocks(t *testing.T) {
	// Each region except the top left comes from a block clipped on one or both edges.
	data := make([]byte, 32)
	data[1], data[9], data[16], data[24], data[25] = 0xf8, 0x07, 0x1f, 0xff, 0xff
	data[8] = 0xe0
	img, err := decodeRaster("DXT1", nil, data, 5, 5, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct {
		x, y int
		want color.NRGBA
	}{
		{3, 3, color.NRGBA{255, 0, 0, 255}}, {4, 3, color.NRGBA{0, 255, 0, 255}},
		{3, 4, color.NRGBA{0, 0, 255, 255}}, {4, 4, color.NRGBA{255, 255, 255, 255}},
	} {
		if got := img.NRGBAAt(p.x, p.y); got != p.want {
			t.Errorf("at (%d,%d) = %v, want %v", p.x, p.y, got, p.want)
		}
	}
	for _, tt := range []struct {
		encoding string
		depth    int
		data     []byte
		want     color.NRGBA
	}{
		{"DXT1", 0, []byte{0, 0, 1, 0, 3, 0, 0, 0}, color.NRGBA{0, 0, 0, 255}},
		{"DXT1", 1, []byte{0, 0, 1, 0, 3, 0, 0, 0}, color.NRGBA{}},
		{"DXT3", 4, []byte{7, 0, 0, 0, 0, 0, 0, 0, 0, 0xf8, 0, 0, 0, 0, 0, 0}, color.NRGBA{255, 0, 0, 119}},
		{"DXT5", 8, []byte{81, 0, 0, 0, 0, 0, 0, 0, 0, 0xf8, 0, 0, 0, 0, 0, 0}, color.NRGBA{255, 0, 0, 81}},
		{"BC5", 0, []byte{81, 0, 0, 0, 0, 0, 0, 0, 30, 0, 0, 0, 0, 0, 0, 0}, color.NRGBA{81, 30, 0, 255}},
	} {
		got, err := decodeRaster(tt.encoding, nil, tt.data, 1, 1, tt.depth)
		if err != nil {
			t.Fatal(err)
		}
		if p := got.NRGBAAt(0, 0); p != tt.want {
			t.Errorf("%s depth %d = %v, want %v", tt.encoding, tt.depth, p, tt.want)
		}
	}
}

func TestRasterRejectsInvalidInput(t *testing.T) {
	for _, tt := range []struct {
		encoding    string
		w, h, depth int
	}{
		{"Paletted", 2, 3, 2}, {"BGRA", 0, 1, 8}, {"DXT5", 1, -1, 8}, {"BC5", math.MaxInt, 2, 0},
		{"DXT1", 100000001, 1, 1}, {"other", 1, 1, 0},
	} {
		if _, err := rasterSize(tt.encoding, tt.w, tt.h, tt.depth); err == nil {
			t.Errorf("accepted %+v", tt)
		}
	}
	if _, err := decodeRaster("Paletted", make([]byte, 1023), []byte{0}, 1, 1, 0); err == nil {
		t.Error("accepted short palette")
	}
	for _, enc := range []string{"Paletted", "BGRA", "DXT1", "DXT3", "DXT5", "BC5"} {
		size, err := rasterSize(enc, 3, 3, 8)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := decodeRaster(enc, make([]byte, 1024), make([]byte, size-1), 3, 3, 8); err == nil {
			t.Errorf("%s accepted a short mipmap", enc)
		}
	}
}
