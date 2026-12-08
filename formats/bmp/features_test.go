package bmp

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"testing"
)

// infoBMP builds a file from explicit on-disk bytes, not decoder helpers.
func infoBMP(width, height, depth int, compression uint32, headerSize int, masks []uint32, palette, pixels []byte) []byte {
	dib := make([]byte, headerSize)
	binary.LittleEndian.PutUint32(dib[0:4], uint32(headerSize))
	binary.LittleEndian.PutUint32(dib[4:8], uint32(width))
	binary.LittleEndian.PutUint32(dib[8:12], uint32(height))
	binary.LittleEndian.PutUint16(dib[12:14], 1)
	binary.LittleEndian.PutUint16(dib[14:16], uint16(depth))
	binary.LittleEndian.PutUint32(dib[16:20], compression)
	binary.LittleEndian.PutUint32(dib[20:24], uint32(len(pixels)))
	binary.LittleEndian.PutUint32(dib[32:36], uint32(len(palette)/4))
	for i, mask := range masks {
		if headerSize == 40 {
			dib = binary.LittleEndian.AppendUint32(dib, mask)
		} else {
			binary.LittleEndian.PutUint32(dib[40+i*4:], mask)
		}
	}
	dib = append(dib, palette...)
	return bmpFile(dib, pixels)
}

func bmpFile(prefix, pixels []byte) []byte {
	b := make([]byte, 14)
	copy(b, "BM")
	binary.LittleEndian.PutUint32(b[2:6], uint32(14+len(prefix)+len(pixels)))
	binary.LittleEndian.PutUint32(b[10:14], uint32(14+len(prefix)))
	b = append(b, prefix...)
	return append(b, pixels...)
}

func assertPixels(t *testing.T, data []byte, width, height int, want []color.NRGBA) {
	t.Helper()
	decoded, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds() != image.Rect(0, 0, width, height) {
		t.Fatalf("bounds = %v", decoded.Bounds())
	}
	for i, expected := range want {
		got := color.NRGBAModel.Convert(decoded.Image.At(i%width, i/width)).(color.NRGBA)
		if got != expected {
			t.Fatalf("pixel(%d,%d) = %v, want %v", i%width, i/width, got, expected)
		}
	}
}

func TestUncompressedDepths(t *testing.T) {
	for _, tc := range []struct {
		depth           int
		pixels, palette []byte
	}{
		{1, []byte{0x80, 0xee, 0xee, 0xee}, []byte{0, 255, 0, 0, 0, 0, 255, 0}},
		{4, []byte{0x10, 0xee, 0xee, 0xee}, []byte{0, 255, 0, 0, 0, 0, 255, 0}},
		{8, []byte{1, 0, 0xee, 0xee}, []byte{0, 255, 0, 0, 0, 0, 255, 0}},
		{16, []byte{0, 0x7c, 0xe0, 3}, nil},
		{24, []byte{0, 0, 255, 0, 255, 0, 0xee, 0xee}, nil},
		{32, []byte{0, 0, 255, 0, 0, 255, 0, 128}, nil},
	} {
		t.Run(fmt.Sprint(tc.depth), func(t *testing.T) {
			b := infoBMP(2, 1, tc.depth, 0, 40, nil, tc.palette, tc.pixels)
			assertPixels(t, b, 2, 1, []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 255}})
			if tc.depth <= 8 {
				decoded, _ := (Decoder{}).Decode(b)
				if _, ok := decoded.Image.(*image.Paletted); !ok {
					t.Fatal("indexed BMP lost paletted output")
				}
			}
		})
	}
}

func TestBitfields(t *testing.T) {
	for _, size := range []int{40, 52, 56, 108, 124} {
		t.Run(fmt.Sprintf("RGB565/header%d", size), func(t *testing.T) {
			// Green's sixth bit used to be decoded as part of red.
			b := infoBMP(2, 1, 16, 3, size, []uint32{0xf800, 0x07e0, 0x001f}, nil, []byte{0xe0, 7, 0, 0xf8})
			assertPixels(t, b, 2, 1, []color.NRGBA{{G: 255, A: 255}, {R: 255, A: 255}})
		})
	}
	for _, tc := range []struct {
		name        string
		depth, size int
		compression uint32
		masks       []uint32
		pixels      []byte
		want        color.NRGBA
	}{
		{"555", 16, 40, 3, []uint32{0x7c00, 0x3e0, 0x1f}, []byte{0x1f, 0x7c, 0, 0}, color.NRGBA{R: 255, B: 255, A: 255}},
		{"generic16", 16, 40, 3, []uint32{0xf, 0xf0, 0xf00}, []byte{0x84, 0x0c, 0, 0}, color.NRGBA{R: 68, G: 136, B: 204, A: 255}},
		{"swapped32", 32, 40, 3, []uint32{0xff, 0xff00, 0xff0000}, []byte{12, 34, 56, 0}, color.NRGBA{R: 12, G: 34, B: 56, A: 255}},
		{"wide32", 32, 40, 3, []uint32{0x3fffffff, 0x40000000, 0x80000000}, []byte{0, 0, 0, 0xa0}, color.NRGBA{R: 128, B: 255, A: 255}},
		{"alpha16", 16, 40, 6, []uint32{0xf00, 0xf0, 0xf, 0xf000}, []byte{0x24, 0x88, 0, 0}, color.NRGBA{R: 136, G: 34, B: 68, A: 136}},
		{"alpha32", 32, 40, 6, []uint32{0xff, 0xff00, 0xff0000, 0xff000000}, []byte{12, 34, 56, 128}, color.NRGBA{R: 12, G: 34, B: 56, A: 128}},
		{"BGRA32", 32, 40, 6, []uint32{0xff0000, 0xff00, 0xff, 0xff000000}, []byte{12, 34, 56, 128}, color.NRGBA{R: 56, G: 34, B: 12, A: 128}},
		{"BGR with 4-bit alpha", 32, 40, 6, []uint32{0xff0000, 0xff00, 0xff, 0xf0000000}, []byte{12, 34, 56, 0x8e}, color.NRGBA{R: 56, G: 34, B: 12, A: 136}},
		{"alphaV3", 32, 56, 3, []uint32{0xff, 0xff00, 0xff0000, 0xff000000}, []byte{12, 34, 56, 128}, color.NRGBA{R: 12, G: 34, B: 56, A: 128}},
		{"alphaV4", 32, 108, 6, []uint32{0xff, 0xff00, 0xff0000, 0xff000000}, []byte{12, 34, 56, 128}, color.NRGBA{R: 12, G: 34, B: 56, A: 128}},
		{"alphaV5", 32, 124, 3, []uint32{0xff, 0xff00, 0xff0000, 0xff000000}, []byte{12, 34, 56, 128}, color.NRGBA{R: 12, G: 34, B: 56, A: 128}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertPixels(t, infoBMP(1, 1, tc.depth, tc.compression, tc.size, tc.masks, nil, tc.pixels), 1, 1, []color.NRGBA{tc.want})
		})
	}
}

func TestRejectInvalidBitfields(t *testing.T) {
	for _, tc := range []struct {
		name        string
		depth       int
		compression uint32
		masks       []uint32
	}{
		{"empty", 16, 3, []uint32{0, 0x7e0, 0x1f}},
		{"overlap", 16, 3, []uint32{0xf800, 0x7e0, 0x3f}},
		{"noncontiguous", 16, 3, []uint32{0xa800, 0x7e0, 0x1f}},
		{"outside16", 16, 3, []uint32{0x1f000, 0x7e0, 0x1f}},
		{"missingRGB", 16, 3, []uint32{0xf800, 0x7e0}},
		{"missingAlpha", 32, 6, []uint32{0xff0000, 0xff00, 0xff}},
		{"emptyAlpha", 32, 6, []uint32{0xff0000, 0xff00, 0xff, 0}},
		{"overlapAlpha", 32, 6, []uint32{0xff0000, 0xff00, 0xff, 0xf00000}},
		{"invalidDepth", 24, 3, []uint32{0xff0000, 0xff00, 0xff}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := infoBMP(1, 1, tc.depth, tc.compression, 40, tc.masks, nil, []byte{0, 0, 0, 0})
			if _, err := (Decoder{}).Decode(b); err == nil {
				t.Fatal("accepted invalid bitfields")
			}
		})
	}
}

func TestOrientationAndStride(t *testing.T) {
	for _, tc := range []struct {
		name                string
		depth               int
		compression         uint32
		masks               []uint32
		palette, red, green []byte
	}{
		{"indexed1", 1, 0, nil, []byte{0, 255, 0, 0, 0, 0, 255, 0}, []byte{0x80, 0xee, 0xee, 0xee}, []byte{0, 0xee, 0xee, 0xee}},
		{"indexed4", 4, 0, nil, []byte{0, 255, 0, 0, 0, 0, 255, 0}, []byte{0x10, 0xee, 0xee, 0xee}, []byte{0, 0xee, 0xee, 0xee}},
		{"indexed8", 8, 0, nil, []byte{0, 255, 0, 0, 0, 0, 255, 0}, []byte{1, 0xee, 0xee, 0xee}, []byte{0, 0xee, 0xee, 0xee}},
		{"RGB555", 16, 0, nil, nil, []byte{0, 0x7c, 0xee, 0xee}, []byte{0xe0, 3, 0xee, 0xee}},
		{"RGB565", 16, 3, []uint32{0xf800, 0x7e0, 0x1f}, nil, []byte{0, 0xf8, 0xee, 0xee}, []byte{0xe0, 7, 0xee, 0xee}},
		{"RGB24", 24, 0, nil, nil, []byte{0, 0, 255, 0xee}, []byte{0, 255, 0, 0xee}},
		{"RGB32", 32, 0, nil, nil, []byte{0, 0, 255, 0}, []byte{0, 255, 0, 0}},
		{"bitfield32", 32, 3, []uint32{0xff, 0xff00, 0xff0000}, nil, []byte{255, 0, 0, 0}, []byte{0, 255, 0, 0}},
		{"alpha32", 32, 6, []uint32{0xff, 0xff00, 0xff0000, 0xff000000}, nil, []byte{255, 0, 0, 255}, []byte{0, 255, 0, 255}},
	} {
		for _, height := range []int{2, -2} {
			t.Run(fmt.Sprintf("%s/height%d", tc.name, height), func(t *testing.T) {
				pixels := append(append([]byte(nil), tc.green...), tc.red...)
				if height < 0 {
					pixels = append(append([]byte(nil), tc.red...), tc.green...)
				}
				assertPixels(t, infoBMP(1, height, tc.depth, tc.compression, 40, tc.masks, tc.palette, pixels), 1, 2, []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 255}})
			})
		}
	}
}
