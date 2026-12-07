package gxtexture

import (
	"image"
	"image/color"
	"slices"
	"testing"
)

func TestDecodeGXTexels(t *testing.T) {
	red := color.NRGBA{R: 255, A: 255}
	blue := color.NRGBA{B: 255, A: 137}
	palette := make([]color.NRGBA, 258)
	palette[1], palette[2], palette[200], palette[257] = red, blue, red, blue

	tests := []struct {
		format PixelFormat
		data   []byte
		want   [2]color.NRGBA
	}{
		{I4, []byte{0x3c}, [2]color.NRGBA{{51, 51, 51, 51}, {204, 204, 204, 204}}},
		{I8, []byte{0x23, 0xac}, [2]color.NRGBA{{35, 35, 35, 35}, {172, 172, 172, 172}}},
		{IA4, []byte{0x3c, 0x05}, [2]color.NRGBA{{204, 204, 204, 51}, {85, 85, 85, 0}}},
		{IA8, []byte{0x40, 0xc0, 0, 0x78}, [2]color.NRGBA{{192, 192, 192, 64}, {120, 120, 120, 0}}},
		{RGB565, []byte{0x8c, 0x43, 0x07, 0xe0}, [2]color.NRGBA{{140, 138, 24, 255}, {0, 255, 0, 255}}},
		{RGB5A3, []byte{0xc4, 0x43, 0x5a, 0xbc}, [2]color.NRGBA{{140, 16, 24, 255}, {170, 187, 204, 182}}},
		{C4, []byte{0x12}, [2]color.NRGBA{red, blue}},
		{C8, []byte{200, 2}, [2]color.NRGBA{red, blue}},
		{C14X2, []byte{0x80, 0x01, 0xc1, 0x01}, [2]color.NRGBA{red, blue}},
	}
	for _, test := range tests {
		t.Run(test.format.String(), func(t *testing.T) {
			data := make([]byte, 32)
			copy(data, test.data)
			decoded, err := DecodePixels(test.format, 2, 1, data, palette)
			if err != nil {
				t.Fatal(err)
			}
			for x, want := range test.want {
				if got := decoded.NRGBAAt(x, 0); got != want {
					t.Errorf("pixel (%d,0) = %v, want %v", x, got, want)
				}
			}
		})
	}
}

func TestDecodeRGBA8PlanesAcrossTiles(t *testing.T) {
	data := make([]byte, 256)
	data[30], data[31], data[62], data[63] = 0x78, 0x12, 0x34, 0x56
	data[64], data[65], data[96], data[97] = 0x87, 0x21, 0x43, 0x65
	data[128], data[129], data[160], data[161] = 0xa4, 0xa1, 0xa2, 0xa3
	data[192], data[193], data[224], data[225] = 0, 0xb1, 0xb2, 0xb3

	decoded, err := DecodePixels(RGBA8, 5, 5, data, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := decoded.Bounds(); got != image.Rect(0, 0, 5, 5) {
		t.Errorf("bounds = %v", got)
	}
	for point, want := range map[image.Point]color.NRGBA{
		{X: 3, Y: 3}: {0x12, 0x34, 0x56, 0x78},
		{X: 4, Y: 0}: {0x21, 0x43, 0x65, 0x87},
		{X: 0, Y: 4}: {0xa1, 0xa2, 0xa3, 0xa4},
		{X: 4, Y: 4}: {0xb1, 0xb2, 0xb3, 0},
	} {
		if got := decoded.NRGBAAt(point.X, point.Y); got != want {
			t.Errorf("pixel %v = %v, want %v", point, got, want)
		}
	}
}

func TestDecodeCMPRSubblockColors(t *testing.T) {
	data := []byte{
		0xf8, 0x00, 0x00, 0x1f, 0x1b, 0, 0, 0,
		0x07, 0xe0, 0, 0, 0, 0, 0, 0,
		0xff, 0xff, 0, 0, 0, 0, 0, 0,
		0x00, 0x1f, 0xf8, 0x00, 0xc0, 0, 0, 0,
	}
	decoded, err := DecodePixels(CMPR, 5, 5, data, nil)
	if err != nil {
		t.Fatal(err)
	}
	for point, want := range map[image.Point]color.NRGBA{
		{X: 0, Y: 0}: {255, 0, 0, 255},
		{X: 1, Y: 0}: {0, 0, 255, 255},
		{X: 2, Y: 0}: {159, 0, 95, 255},
		{X: 3, Y: 0}: {95, 0, 159, 255},
		{X: 4, Y: 0}: {0, 255, 0, 255},
		{X: 0, Y: 4}: {255, 255, 255, 255},
		{X: 4, Y: 4}: {127, 0, 127, 0},
	} {
		if got := decoded.NRGBAAt(point.X, point.Y); got != want {
			t.Errorf("pixel %v = %v, want %v", point, got, want)
		}
	}
}

func TestDecodeGXPaletteEntries(t *testing.T) {
	tests := []struct {
		format PaletteFormat
		data   []byte
		want   []color.NRGBA
	}{
		{PaletteIA8, []byte{0x83, 0xc5, 0, 0x23}, []color.NRGBA{{197, 197, 197, 131}, {35, 35, 35, 0}}},
		{PaletteRGB565, []byte{0x8c, 0x43}, []color.NRGBA{{140, 138, 24, 255}}},
		{PaletteRGB5A3, []byte{0xc4, 0x43, 0x5a, 0xbc}, []color.NRGBA{{140, 16, 24, 255}, {170, 187, 204, 182}}},
	}
	for _, test := range tests {
		decoded, err := DecodePalette(test.format, test.data)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(decoded, test.want) {
			t.Errorf("palette format %v = %v, want %v", test.format, decoded, test.want)
		}
	}
}

func TestDecodeGXPaletteRejectsMalformedEntries(t *testing.T) {
	if _, err := DecodePalette(PaletteIA8, []byte{0x80}); err == nil {
		t.Error("accepted a partial palette entry")
	}
	if _, err := DecodePalette(PaletteFormat(1234), []byte{0, 0}); err == nil {
		t.Error("accepted an undefined palette format")
	}
}

func TestDecodeGXIndexedTexelsChecksVisibleIndices(t *testing.T) {
	data := make([]byte, 32)
	data[0] = 0x02
	palette := []color.NRGBA{{R: 255, A: 255}}
	if _, err := DecodePixels(C4, 2, 1, data, palette); err == nil {
		t.Error("accepted an out-of-range palette index in the image")
	}
	decoded, err := DecodePixels(C4, 1, 1, data, palette)
	if err != nil {
		t.Fatal(err)
	}
	if got := decoded.NRGBAAt(0, 0); got != palette[0] {
		t.Errorf("pixel (0,0) = %v, want %v", got, palette[0])
	}
}

func TestDecodePixelsRequiresCompleteTiles(t *testing.T) {
	img, err := DecodePixels(I4, 1, 1, []byte{0xff}, nil)
	if err == nil || img != nil {
		t.Fatalf("decoded incomplete GX tile: %v, %v", img, err)
	}
}
