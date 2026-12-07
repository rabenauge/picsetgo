package pvr

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"testing"
)

func legacySample(order binary.ByteOrder, w, h int, format, bpp, mipmaps uint32, masks [4]uint32, data []byte) []byte {
	b := make([]byte, 52)
	for i, n := range []uint32{52, uint32(h), uint32(w), mipmaps, format, uint32(len(data)), bpp, masks[0], masks[1], masks[2], masks[3], 0x21525650, 1} {
		order.PutUint32(b[i*4:], n)
	}
	return append(b, data...)
}

func TestLegacyRGBA4444(t *testing.T) {
	// This channel layout and sample are from INGAME.pvr at (182, 5).
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		pixels := make([]byte, 2)
		order.PutUint16(pixels, 0x241f)
		b := legacySample(order, 1, 1, 0x8010, 16, 0, [4]uint32{0xf000, 0xf00, 0xf0, 0xf}, pixels)
		if !(Decoder{}).MatchSignature(b) {
			t.Fatal("header not recognized")
		}
		cfg, err := DecodeConfig(bytes.NewReader(b[:52]))
		if err != nil || cfg.Width != 1 || cfg.Height != 1 {
			t.Fatal(cfg, err)
		}
		img, err := Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		if got := img.At(0, 0); got != (color.NRGBA{34, 68, 17, 255}) {
			t.Errorf("%v pixel %v", order, got)
		}
	}
}

func TestLegacyMasksOrientationAndMips(t *testing.T) {
	b := legacySample(binary.LittleEndian, 1, 2, 0x10113, 16, 1, [4]uint32{0x1f, 0x7e0, 0xf800, 0}, []byte{31, 0, 0, 248, 255, 255})
	img, err := decodeLegacy(b)
	if err != nil {
		t.Fatal(err)
	}
	if img.At(0, 0) != (color.NRGBA{0, 0, 255, 255}) || img.At(0, 1) != (color.NRGBA{255, 0, 0, 255}) || img.Meta["mipmapCount"] != 2 {
		t.Fatal(img.Meta, img.At(0, 0), img.At(0, 1))
	}
	for _, change := range []func([]byte){
		func(p []byte) { binary.LittleEndian.PutUint32(p[20:], 4) }, func(p []byte) { binary.LittleEndian.PutUint32(p[12:], 2) },
		func(p []byte) { binary.LittleEndian.PutUint32(p[28:], 0x7e0) }, func(p []byte) { binary.LittleEndian.PutUint32(p[48:], 6) },
		func(p []byte) { binary.LittleEndian.PutUint32(p[8:], 0xffffffff) }, func(p []byte) { p[44] = 0 },
	} {
		bad := bytes.Clone(b)
		change(bad)
		if got, err := decodeLegacy(bad); err == nil || got != nil {
			t.Fatal("accepted invalid header")
		}
	}
	if _, err := decodeLegacy(b[:len(b)-1]); err == nil {
		t.Fatal("accepted truncated final mip")
	}
}

func TestLegacyByteFormatsAndTwiddle(t *testing.T) {
	for _, tc := range []struct {
		id, bpp uint32
		b       []byte
		want    color.NRGBA
	}{
		{0x12, 32, []byte{11, 22, 33, 44}, color.NRGBA{11, 22, 33, 44}},
		{0x15, 24, []byte{11, 22, 33}, color.NRGBA{11, 22, 33, 255}},
		{0x17, 16, []byte{11, 22}, color.NRGBA{11, 11, 11, 22}},
		{0x1a, 32, []byte{11, 22, 33, 44}, color.NRGBA{33, 22, 11, 44}},
	} {
		img, err := decodeLegacy(legacySample(binary.LittleEndian, 1, 1, tc.id, tc.bpp, 0, [4]uint32{}, tc.b))
		if err != nil {
			t.Fatal(err)
		}
		if got := img.At(0, 0); got != tc.want {
			t.Errorf("format %x: %v want %v", tc.id, got, tc.want)
		}
	}
	img, err := decodeLegacy(legacySample(binary.LittleEndian, 2, 2, 0x216, 8, 0, [4]uint32{}, []byte{1, 2, 3, 4}))
	if err != nil {
		t.Fatal(err)
	}
	if got := img.At(1, 0); got != (color.NRGBA{3, 3, 3, 255}) {
		t.Fatal(got)
	}
}

func TestLegacyPVRTC(t *testing.T) {
	for _, tc := range []struct{ id, bpp uint32 }{{12, 2}, {13, 4}, {0x18, 2}, {0x19, 4}} {
		for _, alpha := range []bool{false, true} {
			id := tc.id
			if alpha {
				id |= 0x8000
			}
			b := legacySample(binary.LittleEndian, 8, 8, id, tc.bpp, 0, [4]uint32{}, make([]byte, 32))
			img, err := decodeLegacy(b)
			if err != nil {
				t.Fatal(err)
			}
			want := color.NRGBA{}
			if !alpha {
				want.A = 255
			}
			if got := img.At(7, 7); got != want {
				t.Fatalf("%x: %v want %v", id, got, want)
			}
		}
	}
}

func TestLegacyBlockFormats(t *testing.T) {
	// All color blocks select a dark red RGB565 endpoint. DXT2 and DXT4
	// store associated RGB, so their straight red samples are brighter.
	bc1 := []byte{0, 0x40, 0, 0, 0, 0, 0, 0}
	bc2 := append(bytes.Repeat([]byte{0x55}, 8), bc1...)
	bc3 := append([]byte{153, 0, 0, 0, 0, 0, 0, 0}, bc1...)
	bc4 := []byte{128, 0, 0, 0, 0, 0, 0, 0}
	bc5 := append(bytes.Clone(bc4), 127, 0, 0, 0, 0, 0, 0, 0)
	for _, tc := range []struct {
		id   uint32
		name string
		data []byte
		want color.NRGBA
		srgb bool
	}{
		{0x20, "DXT1", bc1, color.NRGBA{65, 0, 0, 255}, false},
		{0x21, "DXT2", bc2, color.NRGBA{195, 0, 0, 85}, false},
		{0x22, "DXT3", bc2, color.NRGBA{65, 0, 0, 85}, false},
		{0x23, "DXT4", bc3, color.NRGBA{108, 0, 0, 153}, false},
		{0x24, "DXT5", bc3, color.NRGBA{65, 0, 0, 153}, false},
		{0x80, "BC1_UNORM", bc1, color.NRGBA{65, 0, 0, 255}, false},
		{0x81, "BC1_UNORM_SRGB", bc1, color.NRGBA{65, 0, 0, 255}, true},
		{0x82, "BC2_UNORM", bc2, color.NRGBA{65, 0, 0, 85}, false},
		{0x83, "BC2_UNORM_SRGB", bc2, color.NRGBA{65, 0, 0, 85}, true},
		{0x84, "BC3_UNORM", bc3, color.NRGBA{65, 0, 0, 153}, false},
		{0x85, "BC3_UNORM_SRGB", bc3, color.NRGBA{65, 0, 0, 153}, true},
		{0x86, "BC4_UNORM", bc4, color.NRGBA{128, 128, 128, 255}, false},
		{0x87, "BC4_SNORM", bc4, color.NRGBA{0, 0, 0, 255}, false},
		{0x88, "BC5_UNORM", bc5, color.NRGBA{128, 127, 0, 255}, false},
		{0x89, "BC5_SNORM", bc5, color.NRGBA{0, 255, 0, 255}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := legacySample(binary.LittleEndian, 3, 2, tc.id, uint32(len(tc.data)/2), 0, [4]uint32{}, tc.data)
			cfg, err := DecodeConfig(bytes.NewReader(b[:52]))
			if err != nil || cfg.Width != 3 || cfg.Height != 2 || cfg.ColorModel != color.NRGBAModel {
				t.Fatal(cfg, err)
			}
			im, err := (Decoder{}).Decode(b)
			if err != nil {
				t.Fatal(err)
			}
			if im.At(2, 1) != tc.want || im.Meta["pixelFormat"] != tc.name || im.Meta["sRGB"] != tc.srgb {
				t.Fatal(im.At(2, 1), im.Meta)
			}
		})
	}
}

func TestLegacyBCMipSizesAndVerticalFlip(t *testing.T) {
	// A 5x6 BC1 image has four blocks. Each of its two smaller mips
	// occupies one full block, even the final 1x1 level.
	payload := make([]byte, 6*8)
	for i, rgb := range []uint16{0xf800, 0x07e0, 0x001f, 0xffff, 0, 0} {
		binary.LittleEndian.PutUint16(payload[i*8:], rgb)
	}
	b := legacySample(binary.BigEndian, 5, 6, 0x20|legacyMipmaps|legacyFlip, 4, 2, [4]uint32{}, payload)
	im, err := (Decoder{}).Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct {
		x, y int
		want color.NRGBA
	}{
		{0, 5, color.NRGBA{255, 0, 0, 255}}, {4, 2, color.NRGBA{0, 255, 0, 255}},
		{0, 1, color.NRGBA{0, 0, 255, 255}}, {4, 0, color.NRGBA{255, 255, 255, 255}},
	} {
		if got := im.At(p.x, p.y); got != p.want {
			t.Errorf("pixel (%d,%d) = %v, want %v", p.x, p.y, got, p.want)
		}
	}
	if im.Meta["mipmapCount"] != 3 {
		t.Fatal(im.Meta)
	}
	for _, n := range []int{52 + 31, len(b) - 1} {
		if _, err := (Decoder{}).Decode(b[:n]); err == nil {
			t.Fatalf("accepted %d bytes", n)
		}
	}
	binary.BigEndian.PutUint32(b[20:], 32)
	if _, err := DecodeConfig(bytes.NewReader(b[:52])); err == nil {
		t.Fatal("accepted surface size that omits mips")
	}
}

func TestLegacyBCInvalidHeaders(t *testing.T) {
	for _, tc := range []struct {
		id, bpp uint32
	}{
		{0x20, 8}, {0x24, 4}, {0x20 | legacyTwiddle, 4}, {0x8a, 8},
	} {
		b := legacySample(binary.LittleEndian, 4, 4, tc.id, tc.bpp, 0, [4]uint32{}, make([]byte, tc.bpp*2))
		if _, err := DecodeConfig(bytes.NewReader(b[:52])); err == nil {
			t.Errorf("accepted format %#x at %d bpp", tc.id, tc.bpp)
		}
	}
}
