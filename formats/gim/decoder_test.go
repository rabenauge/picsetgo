package gim

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"image/color"
	"testing"
)

func chunk(bo binary.ByteOrder, kind, next int, payload []byte) []byte {
	out := make([]byte, 16+len(payload))
	bo.PutUint16(out, uint16(kind))
	bo.PutUint32(out[4:], uint32(len(out)))
	bo.PutUint32(out[8:], uint32(next))
	bo.PutUint32(out[12:], 16)
	copy(out[16:], payload)
	return out
}

func surfaceBlock(bo binary.ByteOrder, kind, format, order, w, h, depth, pitch, align int, pixels []byte) []byte {
	data := make([]byte, 64+len(pixels))
	for offset, value := range map[int]int{0: 48, 4: format, 6: order, 8: w, 10: h, 12: depth, 14: pitch, 16: align, 18: 2, 40: 1, 42: 1, 44: 3, 46: 1} {
		bo.PutUint16(data[offset:], uint16(value))
	}
	bo.PutUint32(data[24:], 48)
	bo.PutUint32(data[28:], 64)
	bo.PutUint32(data[32:], uint32(len(data)))
	bo.PutUint32(data[48:], 64)
	copy(data[64:], pixels)
	return chunk(bo, kind, 16+len(data), data)
}

func fixture(bo binary.ByteOrder, children ...[]byte) []byte {
	data := make([]byte, 16)
	if bo == binary.BigEndian {
		copy(data, ".GIM1.00\x00PSP")
	} else {
		copy(data, "MIG.00.1PSP\x00")
	}
	return append(data, chunk(bo, 2, 16, chunk(bo, 3, 16, bytes.Join(children, nil)))...)
}

// Both pixel arrays and header fields are transcribed from GimConv's published
// 4x2_CA5Exy_32bits examples at https://www.psdevwiki.com/ps3/Talk:GimConv.
func TestGimConvExamples(t *testing.T) {
	bo := binary.BigEndian
	for _, tc := range []struct {
		name, encoded               string
		format, depth, pitch, align int
		first, last                 color.NRGBA
	}{
		{"RGBA8888", "ca5e1100ca5e1200ca5e1300ca5e1400ca5e2100ca5e2200ca5e2300ca5e2400", 3, 32, 16, 1, color.NRGBA{202, 94, 17, 0}, color.NRGBA{202, 94, 36, 0}},
		{"DXT5", "ff00499224499224e4cae2ca55000000", 10, 8, 4, 4, color.NRGBA{205, 93, 16, 0}, color.NRGBA{205, 93, 32, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pixels, err := hex.DecodeString(tc.encoded)
			if err != nil {
				t.Fatal(err)
			}
			data := fixture(bo, surfaceBlock(bo, 4, tc.format, 0, 4, 2, tc.depth, tc.pitch, tc.align, pixels))
			img, err := Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if got := img.At(0, 0); got != tc.first {
				t.Errorf("first = %v, want %v", got, tc.first)
			}
			if got := img.At(3, 1); got != tc.last {
				t.Errorf("last = %v, want %v", got, tc.last)
			}
			cfg, err := DecodeConfig(bytes.NewReader(data[:128]))
			if err != nil || cfg.Width != 4 || cfg.Height != 2 || cfg.ColorModel != color.NRGBAModel {
				t.Errorf("config = %v, %v", cfg, err)
			}
		})
	}
}

func TestPSPDirectAndCompressed(t *testing.T) {
	bo := binary.LittleEndian
	for _, tc := range []struct {
		name                string
		format, depth, w, h int
		pixels              []byte
		want                color.NRGBA
	}{
		{"5650", 0, 16, 1, 1, []byte{0x1f, 0}, color.NRGBA{255, 0, 0, 255}},
		{"5551", 1, 16, 1, 1, []byte{0, 0xfc}, color.NRGBA{0, 0, 255, 255}},
		{"4444", 2, 16, 1, 1, []byte{0x42, 0x86}, color.NRGBA{34, 68, 102, 136}},
		{"DXT1", 8, 4, 4, 4, []byte{0x55, 0, 0, 0, 0, 0xf8, 0x1f, 0}, color.NRGBA{0, 0, 255, 255}},
		{"DXT3", 9, 8, 4, 4, []byte{0x55, 0, 0, 0, 0, 0xf8, 0x1f, 0, 0x33, 0, 0, 0, 0, 0, 0, 0}, color.NRGBA{0, 0, 255, 51}},
		{"DXT5", 10, 8, 4, 4, []byte{0x55, 0, 0, 0, 0, 0xf8, 0x1f, 0, 0, 0, 0, 0, 0, 0, 78, 100}, color.NRGBA{0, 0, 255, 78}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := fixture(bo, surfaceBlock(bo, 4, tc.format, 0, tc.w, tc.h, tc.depth, 1, 1, tc.pixels))
			img, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if got := img.At(0, 0); got != tc.want {
				t.Errorf("pixel = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIndexedLayouts(t *testing.T) {
	bo := binary.LittleEndian
	pal := surfaceBlock(bo, 5, 3, 0, 3, 1, 32, 1, 1, []byte{0, 0, 0, 0, 11, 22, 33, 44, 55, 66, 77, 88})
	tiled := make([]byte, 512)
	tiled[0], tiled[128], tiled[256] = 1, 2, 2
	for _, tc := range []struct {
		name                                             string
		format, depth, order, width, height, pitch, x, y int
		pixels                                           []byte
	}{
		{"low nibble first and row padding", 4, 4, 0, 3, 2, 4, 2, 1, []byte{0x21, 0, 0xff, 0xff, 0x11, 2, 0xff, 0xff}},
		{"PSP tiles across and down", 5, 8, 1, 17, 9, 16, 16, 0, tiled},
		{"wide index", 6, 16, 0, 2, 1, 1, 1, 0, []byte{1, 0, 2, 0}},
		{"32-bit index", 7, 32, 0, 2, 1, 1, 1, 0, []byte{1, 0, 0, 0, 2, 0, 0, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			im := surfaceBlock(bo, 4, tc.format, tc.order, tc.width, tc.height, tc.depth, tc.pitch, 1, tc.pixels)
			for _, data := range [][]byte{fixture(bo, pal, im), fixture(bo, im, pal)} {
				img, err := (Decoder{}).Decode(data)
				if err != nil {
					t.Fatal(err)
				}
				if got := img.At(0, 0); got != (color.NRGBA{11, 22, 33, 44}) {
					t.Fatal(got)
				}
				if got := img.At(tc.x, tc.y); got != (color.NRGBA{55, 66, 77, 88}) {
					t.Fatal(got)
				}
				if tc.order == 1 && img.At(0, 8) != (color.NRGBA{55, 66, 77, 88}) {
					t.Fatal("second tile row")
				}
			}
		})
	}
}

func TestInvalidLayouts(t *testing.T) {
	bo := binary.LittleEndian
	base := fixture(bo, surfaceBlock(bo, 4, 3, 0, 1, 1, 32, 4, 1, []byte{1, 2, 3, 4}))
	for name, modify := range map[string]func([]byte){
		"root bounds":                func(b []byte) { bo.PutUint32(b[20:], 0xffffffff) },
		"child overlaps header":      func(b []byte) { bo.PutUint32(b[24:], 4) },
		"image outside picture":      func(b []byte) { bo.PutUint32(b[36:], 32) },
		"index overlaps header":      func(b []byte) { bo.PutUint32(b[88:], 4) },
		"frame offset outside block": func(b []byte) { bo.PutUint32(b[112:], 0xffffffff) },
		"truncated base level":       func(b []byte) { bo.PutUint16(b[72:], 2) },
		"excessive dimensions":       func(b []byte) { bo.PutUint32(b[72:], 0xffffffff) },
		"unsupported format":         func(b []byte) { bo.PutUint16(b[68:], 0x200) },
		"unsupported order":          func(b []byte) { bo.PutUint16(b[70:], 0xffff) },
	} {
		t.Run(name, func(t *testing.T) {
			data := bytes.Clone(base)
			modify(data)
			if _, err := (Decoder{}).Decode(data); err == nil {
				t.Fatal("accepted invalid GIM")
			}
			if _, err := DecodeConfig(bytes.NewReader(data)); err == nil {
				t.Fatal("accepted invalid GIM header")
			}
		})
	}
	for i := range len(base) {
		if _, err := (Decoder{}).Decode(base[:i]); err == nil {
			t.Fatalf("accepted prefix %d", i)
		}
	}
	img := surfaceBlock(bo, 4, 5, 0, 1, 1, 8, 1, 1, []byte{2})
	pal := surfaceBlock(bo, 5, 3, 0, 1, 1, 32, 1, 1, []byte{0, 0, 0, 0})
	for _, data := range [][]byte{fixture(bo, img), fixture(bo, pal, img)} {
		if _, err := (Decoder{}).Decode(data); err == nil {
			t.Fatal("accepted missing palette entry")
		}
	}
}

func TestExtendedDXTAndOrder(t *testing.T) {
	// Extended DXT codes retain the PSP block representation in either file
	// byte order. The order flag does not tile compressed samples.
	for _, bo := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		for _, tc := range []struct {
			format, depth int
			block         []byte
			alpha         byte
		}{
			{0x108, 4, []byte{0x55, 0, 0, 0, 0, 0xf8, 0x1f, 0}, 255},
			{0x109, 8, []byte{0x55, 0, 0, 0, 0, 0xf8, 0x1f, 0, 0x33, 0, 0, 0, 0, 0, 0, 0}, 51},
			{0x10a, 8, []byte{0x55, 0, 0, 0, 0, 0xf8, 0x1f, 0, 0, 0, 0, 0, 0, 0, 78, 100}, 78},
		} {
			data := fixture(bo, surfaceBlock(bo, 4, tc.format, 1, 4, 4, tc.depth, 1, 4, tc.block))
			img, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatalf("%v %#x: %v", bo, tc.format, err)
			}
			if got := img.At(0, 0); got != (color.NRGBA{0, 0, 255, tc.alpha}) {
				t.Fatalf("%v %#x: %v", bo, tc.format, got)
			}
		}
	}
}

func TestBaseFrameAndLevel(t *testing.T) {
	bo := binary.LittleEndian
	pixels := []byte{10, 20, 30, 40, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	b := surfaceBlock(bo, 4, 3, 0, 1, 1, 32, 1, 1, pixels)
	bo.PutUint16(b[16+42:], 2)
	bo.PutUint16(b[16+46:], 2)
	for i, off := range []uint32{64, 68, 72, 76} {
		bo.PutUint32(b[16+48+i*4:], off)
	}
	im, err := (Decoder{}).Decode(fixture(bo, b))
	if err != nil {
		t.Fatal(err)
	}
	if got := im.At(0, 0); got != (color.NRGBA{10, 20, 30, 40}) || im.Meta["mipmapCount"] != 2 || im.Meta["frameCount"] != 2 {
		t.Fatal(got, im.Meta)
	}
	bo.PutUint32(b[16+52:], 65)
	if _, err := (Decoder{}).Decode(fixture(bo, b)); err == nil {
		t.Fatal("base raster overlapped next level")
	}
}

func FuzzDecode(f *testing.F) {
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		f.Add(fixture(order, surfaceBlock(order, 4, 3, 0, 1, 1, 32, 1, 1, []byte{123, 45, 67, 89})))
		f.Add(fixture(order, surfaceBlock(order, 5, 2, 0, 1, 1, 16, 2, 1, []byte{0xff, 0xff}), surfaceBlock(order, 4, 4, 0, 1, 1, 4, 1, 1, []byte{0})))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		// The shortest supported encoding uses four bits per pixel.
		if len(b) > 32768 {
			t.Skip()
		}
		img, err := (Decoder{}).Decode(b)
		if err != nil {
			return
		}
		cfg, err := DecodeConfig(bytes.NewReader(b))
		if err != nil || cfg.Width != img.Bounds().Dx() || cfg.Height != img.Bounds().Dy() {
			t.Fatalf("config %v, %v; image %v", cfg, err, img.Bounds())
		}
	})
}
