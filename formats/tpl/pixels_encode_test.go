package tpl

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"testing"
)

func TestEncodeDirectGXTileBytes(t *testing.T) {
	tests := []struct {
		name         string
		format       PixelFormat
		tileWidth    int
		tileBytes    int
		firstPixels  []byte
		secondTile   []byte
		firstGBPlane []byte
	}{
		{"I4", I4, 8, 32, []byte{0x3f}, []byte{0xf0}, nil},
		{"I8", I8, 8, 32, []byte{0x33, 0xff}, []byte{0xff}, nil},
		{"IA4", IA4, 8, 32, []byte{0x63, 0xff}, []byte{0xff}, nil},
		{"IA8", IA8, 4, 32, []byte{0x6d, 0x33, 0xff, 0xff}, []byte{0xff, 0xff}, nil},
		{"RGB565", RGB565, 4, 32, []byte{0x31, 0xa6, 0xff, 0xff}, []byte{0xff, 0xff}, nil},
		{"RGB5A3", RGB5A3, 4, 32, []byte{0x33, 0x33, 0xff, 0xff}, []byte{0xff, 0xff}, nil},
		{"RGBA8", RGBA8, 4, 64, []byte{0x6d, 0x33, 0xff, 0xff}, []byte{0xff, 0xff}, []byte{0x33, 0x33, 0xff, 0xff, 0x34, 0x56}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img := image.NewNRGBA(image.Rect(-3, 7, -2+tt.tileWidth, 8))
			img.SetNRGBA(-3, 7, color.NRGBA{R: 51, G: 51, B: 51, A: 109})
			img.SetNRGBA(-2, 7, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			img.SetNRGBA(tt.tileWidth-3, 7, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			if tt.format == RGBA8 {
				img.SetNRGBA(-1, 7, color.NRGBA{R: 18, G: 52, B: 86, A: 0})
			}
			levels, palette, err := encodeTexturePixels(tt.format, PaletteIA8, []image.Image{img})
			if err != nil {
				t.Fatal(err)
			}
			if len(levels) != 1 || len(levels[0]) != 2*tt.tileBytes || len(palette) != 0 {
				t.Fatalf("got %d levels, payloads %x, palette %x", len(levels), levels, palette)
			}
			want := make([]byte, 2*tt.tileBytes)
			copy(want, tt.firstPixels)
			copy(want[tt.tileBytes:], tt.secondTile)
			if tt.format == RGBA8 {
				want[5] = 18
				copy(want[32:], tt.firstGBPlane)
				want[96], want[97] = 255, 255
			}
			if !bytes.Equal(levels[0], want) {
				t.Fatalf("encoded level = %x, want %x", levels[0], want)
			}
		})
	}
}

func TestEncodeGXPaletteSharedAcrossMipLevels(t *testing.T) {
	tests := []struct {
		name       string
		format     PixelFormat
		palette    PaletteFormat
		base       []byte
		mip        []byte
		wantColors []byte
	}{
		{"C4/RGB5A3", C4, PaletteRGB5A3, []byte{0x01}, []byte{0x20}, []byte{0xfc, 0x00, 0x50, 0xf0, 0x80, 0x1f}},
		{"C8/RGB565", C8, PaletteRGB565, []byte{0x00, 0x01}, []byte{0x02}, []byte{0xf8, 0x00, 0x07, 0xe0, 0x00, 0x1f}},
		{"C14X2/IA8", C14X2, PaletteIA8, []byte{0x00, 0x00, 0x00, 0x01}, []byte{0x00, 0x02}, []byte{0xff, 0x4c, 0xbf, 0x96, 0xff, 0x1d}},
	}
	base := image.NewNRGBA(image.Rect(3, 7, 5, 8))
	base.SetNRGBA(3, 7, color.NRGBA{R: 255, A: 255})
	base.SetNRGBA(4, 7, color.NRGBA{G: 255, A: 191})
	mip := image.NewNRGBA(image.Rect(-1, -2, 0, -1))
	mip.SetNRGBA(-1, -2, color.NRGBA{B: 255, A: 255})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			levels, palette, err := encodeTexturePixels(tt.format, tt.palette, []image.Image{base, mip})
			if err != nil {
				t.Fatal(err)
			}
			if len(levels) != 2 || len(levels[0]) != 32 || len(levels[1]) != 32 {
				t.Fatalf("got payloads %x, want two 32-byte levels", levels)
			}
			wantBase, wantMip := make([]byte, 32), make([]byte, 32)
			copy(wantBase, tt.base)
			copy(wantMip, tt.mip)
			if !bytes.Equal(levels[0], wantBase) || !bytes.Equal(levels[1], wantMip) {
				t.Fatalf("encoded levels = %x, want [%x %x]", levels, wantBase, wantMip)
			}
			if !bytes.Equal(palette, tt.wantColors) {
				t.Fatalf("encoded palette = %x, want %x", palette, tt.wantColors)
			}
		})
	}
}

func TestEncodeGXPaletteQuantizesToIndexCapacity(t *testing.T) {
	tests := []struct {
		name   string
		format PixelFormat
		limit  int
	}{
		{"C4", C4, 16},
		{"C8", C8, 256},
		{"C14X2", C14X2, 16384},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img := image.NewNRGBA(image.Rect(0, 0, 256, tt.limit/256+1))
			for i := range tt.limit + 1 {
				gray := byte(i)
				img.SetNRGBA(i%256, i/256, color.NRGBA{R: gray, G: gray, B: gray, A: byte(i >> 8)})
			}
			levels, palette, err := encodeTexturePixels(tt.format, PaletteIA8, []image.Image{img})
			if err != nil {
				t.Fatal(err)
			}
			if len(palette) != tt.limit*2 {
				t.Fatalf("palette has %d entries, want %d", len(palette)/2, tt.limit)
			}
			again, againPalette, err := encodeTexturePixels(tt.format, PaletteIA8, []image.Image{img})
			if err != nil || !bytes.Equal(levels[0], again[0]) || !bytes.Equal(palette, againPalette) {
				t.Fatal("encoding repeated inputs changed the result")
			}
			indices := make(map[uint16]bool)
			switch tt.format {
			case C4:
				for _, packed := range levels[0] {
					indices[uint16(packed>>4)] = true
					indices[uint16(packed&15)] = true
				}
			case C8:
				for _, index := range levels[0] {
					indices[uint16(index)] = true
				}
			case C14X2:
				for i := 0; i < len(levels[0]); i += 2 {
					indices[binary.BigEndian.Uint16(levels[0][i:])] = true
				}
			}
			for index := range indices {
				if int(index) >= tt.limit {
					t.Fatalf("out-of-range index %d", index)
				}
			}
			if len(indices) != tt.limit {
				t.Fatalf("indices use %d entries, want %d", len(indices), tt.limit)
			}
		})
	}
}

func TestEncodeCMPRSubtileOrderAndSelectors(t *testing.T) {
	img := image.NewNRGBA(image.Rect(-4, -2, 2, 3))
	row := []color.NRGBA{{R: 255, A: 255}, {A: 255}, {R: 45, A: 255}, {R: 160, A: 255}, {G: 255, A: 128}, {R: 255, A: 127}}
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x, c := range row {
			if y == 2 {
				c = color.NRGBA{B: 255, A: 255}
				if x >= 4 {
					c = color.NRGBA{R: 255, B: 255, A: 255}
				}
			}
			img.SetNRGBA(x-4, y, c)
		}
	}
	levels, palette, err := encodeTexturePixels(CMPR, PaletteIA8, []image.Image{img})
	if err != nil {
		t.Fatal(err)
	}
	if len(levels) != 1 || len(levels[0]) != 32 || len(palette) != 0 {
		t.Fatalf("got %d levels, payloads %x, palette %x", len(levels), levels, palette)
	}
	payload := levels[0]
	// For the red/black block GX's darker interpolant has red 95, so red
	// 45 selects black. Standard BC1 uses red 85 and selects differently.
	if want := []byte{0xf8, 0x00, 0x00, 0x00, 0x16, 0x16, 0x16, 0x16}; !bytes.Equal(payload[:8], want) {
		t.Fatalf("top-left block = %x, want %x", payload[:8], want)
	}
	if got := payload[8:16]; !bytes.Equal(got, []byte{0x07, 0xe0, 0x07, 0xe0, 0x3f, 0x3f, 0x3f, 0x3f}) {
		t.Fatalf("top-right block = %x", got)
	}
	for i, wantColor := range []uint16{0x001f, 0xf81f} {
		block := payload[16+i*8:]
		c0, c1 := binary.BigEndian.Uint16(block[:2]), binary.BigEndian.Uint16(block[2:4])
		for _, row := range block[4:8] {
			for shift := range 4 {
				selector := (row >> (6 - 2*shift)) & 3
				if (selector == 0 && c0 == wantColor) || (selector == 1 && c1 == wantColor) {
					continue
				}
				t.Fatalf("bottom block %d uses unexpected selector %d in %x", i, selector, block[:8])
			}
		}
	}
}

func TestEncodeCMPRFullyTransparentBlock(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, B: 255, A: 0})
	levels, _, err := encodeTexturePixels(CMPR, PaletteIA8, []image.Image{img})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(levels[0]); i += 8 {
		q := levels[0][i : i+8]
		if binary.BigEndian.Uint16(q[:2]) > binary.BigEndian.Uint16(q[2:4]) || !bytes.Equal(q[4:], []byte{0xff, 0xff, 0xff, 0xff}) {
			t.Fatalf("no transparent selector for transparent texel in %x", q)
		}
	}
}

func TestEncodeGXRGBA8PreservesStraightAlphaFromNRGBA64(t *testing.T) {
	img := image.NewNRGBA64(image.Rect(0, 0, 1, 1))
	img.SetNRGBA64(0, 0, color.NRGBA64{R: 0x00ff, G: 0x3456, B: 0x5678})
	levels, _, err := encodeTexturePixels(RGBA8, PaletteIA8, []image.Image{img})
	if err != nil {
		t.Fatal(err)
	}
	want := make([]byte, 64)
	want[1], want[32], want[33] = 1, 0x34, 0x56
	if !bytes.Equal(levels[0], want) {
		t.Fatalf("encoded level = %x, want %x", levels[0], want)
	}
}
