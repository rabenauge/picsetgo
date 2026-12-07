package bmp

import (
	"encoding/binary"
	"fmt"
	"image/color"
	"testing"
)

func TestRejectInvalidBMPHeadersAndOffsets(t *testing.T) {
	valid := infoBMP(1, 1, 24, 0, 40, nil, nil, []byte{12, 34, 56, 0})
	for _, tc := range []struct {
		name   string
		offset int
		value  uint32
	}{
		{"offset zero", 10, 0}, {"offset in file header", 10, 10}, {"offset at DIB", 10, 14}, {"offset in DIB", 10, 40},
		{"offset at EOF", 10, uint32(len(valid))}, {"offset beyond EOF", 10, 0xffffffff},
		{"unknown header", 14, 64}, {"oversized header", 14, 0xffffffff}, {"short extension", 14, 108},
		{"width zero", 18, 0}, {"width negative", 18, 0xffffffff}, {"width max", 18, 0x7fffffff},
		{"height zero", 22, 0}, {"height min", 22, 0x80000000}, {"height max", 22, 0x7fffffff},
		{"huge color table", 46, 0xffffffff}, {"JPEG", 30, 4}, {"PNG", 30, 5}, {"unknown compression", 30, 0xffffffff},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := append([]byte(nil), valid...)
			binary.LittleEndian.PutUint32(b[tc.offset:], tc.value)
			if _, err := (Decoder{}).Decode(b); err == nil {
				t.Fatal("accepted invalid BMP")
			}
		})
	}
	for _, tc := range []struct {
		name   string
		offset int
		value  uint16
	}{{"planes", 26, 2}, {"depth0", 28, 0}, {"depth2", 28, 2}, {"depth64", 28, 64}} {
		t.Run(tc.name, func(t *testing.T) {
			b := append([]byte(nil), valid...)
			binary.LittleEndian.PutUint16(b[tc.offset:], tc.value)
			if _, err := (Decoder{}).Decode(b); err == nil {
				t.Fatal("accepted invalid BMP")
			}
		})
	}
	b := append([]byte(nil), valid...)
	binary.LittleEndian.PutUint32(b[18:22], 100001)
	binary.LittleEndian.PutUint32(b[22:26], 1000)
	if _, err := (Decoder{}).Decode(b); err == nil {
		t.Fatal("accepted excessive pixel count")
	}
}

func TestBMPPixelOffsetGapAndColorTable(t *testing.T) {
	b := infoBMP(1, 1, 24, 0, 40, nil, []byte{0, 0, 0, 0}, []byte{12, 34, 56, 0})
	assertPixels(t, b, 1, 1, []color.NRGBA{{R: 56, G: 34, B: 12, A: 255}})
	start := int(binary.LittleEndian.Uint32(b[10:14]))
	gapped := append(append(append([]byte(nil), b[:start]...), 0xee, 0xee, 0xee), b[start:]...)
	binary.LittleEndian.PutUint32(gapped[10:14], uint32(start+3))
	binary.LittleEndian.PutUint32(gapped[2:6], uint32(len(gapped)))
	assertPixels(t, gapped, 1, 1, []color.NRGBA{{R: 56, G: 34, B: 12, A: 255}})
}

func TestRejectInvalidIndexedBMP(t *testing.T) {
	for _, depth := range []int{1, 4, 8} {
		t.Run(fmt.Sprint(depth), func(t *testing.T) {
			b := infoBMP(1, 1, depth, 0, 40, nil, []byte{0, 0, 0, 0}, []byte{0xff, 0, 0, 0})
			if _, err := (Decoder{}).Decode(b); err == nil {
				t.Fatal("accepted out-of-range palette index")
			}
			b = infoBMP(1, 1, depth, 0, 40, nil, make([]byte, 4*(1<<depth)), []byte{0, 0, 0, 0})
			binary.LittleEndian.PutUint32(b[46:50], uint32(1<<depth)+1)
			if _, err := (Decoder{}).Decode(b); err == nil {
				t.Fatal("accepted excessive palette size")
			}
			b = infoBMP(1, 1, depth, 0, 40, nil, []byte{0, 0, 0, 0}, []byte{0, 0, 0, 0})
			binary.LittleEndian.PutUint32(b[10:14], 54)
			if _, err := (Decoder{}).Decode(b); err == nil {
				t.Fatal("accepted pixel data overlapping palette")
			}
		})
	}
}

func TestBMPTruncationAtEveryByte(t *testing.T) {
	files := [][]byte{
		infoBMP(1, 1, 24, 0, 40, nil, nil, []byte{12, 34, 56, 0}),
		infoBMP(1, 1, 16, 3, 40, []uint32{0xf800, 0x7e0, 0x1f}, nil, []byte{0, 0, 0, 0}),
		infoBMP(1, 1, 32, 6, 56, []uint32{0xff, 0xff00, 0xff0000, 0xff000000}, nil, []byte{12, 34, 56, 128}),
		infoBMP(1, 1, 32, 3, 124, []uint32{0xff, 0xff00, 0xff0000, 0xff000000}, nil, []byte{12, 34, 56, 128}),
		infoBMP(1, 1, 8, 0, 40, nil, []byte{0, 0, 0, 0}, []byte{0, 0, 0, 0}),
		infoBMP(1, 1, 8, 1, 40, nil, []byte{0, 0, 0, 0}, []byte{1, 0, 0, 1}),
		coreBMP(1, 1, 1, []byte{0, 0, 0, 255, 255, 255}, []byte{0, 0, 0, 0}),
	}
	for i, b := range files {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			for n := 0; n < len(b); n++ {
				if _, err := (Decoder{}).Decode(b[:n]); err == nil {
					t.Fatalf("accepted %d/%d bytes", n, len(b))
				}
			}
		})
	}
}

func TestRejectAlphaMaskWithoutHeaderSpace(t *testing.T) {
	b := infoBMP(1, 1, 32, 6, 52, []uint32{0xff, 0xff00, 0xff0000}, nil, []byte{12, 34, 56, 128})
	if _, err := (Decoder{}).Decode(b); err == nil {
		t.Fatal("52-byte header has no alpha mask field")
	}
	b = infoBMP(1, 1, 32, 6, 56, []uint32{0xff, 0xff00, 0xff0000, 0xa0000000}, nil, []byte{12, 34, 56, 128})
	if _, err := (Decoder{}).Decode(b); err == nil {
		t.Fatal("accepted noncontiguous alpha mask")
	}
}

func TestIndexedPixelsAcrossByteBoundaries(t *testing.T) {
	palette := []byte{0, 255, 0, 0, 0, 0, 255, 0}
	for _, tc := range []struct {
		depth, width    int
		pixels, indices []byte
	}{
		{1, 9, []byte{0xaa, 0x80, 0xee, 0xee}, []byte{1, 0, 1, 0, 1, 0, 1, 0, 1}},
		{4, 3, []byte{0x10, 0x1f, 0xee, 0xee}, []byte{1, 0, 1}},
		{8, 5, []byte{1, 0, 1, 0, 1, 0xee, 0xee, 0xee}, []byte{1, 0, 1, 0, 1}},
	} {
		t.Run(fmt.Sprint(tc.depth), func(t *testing.T) {
			want := make([]color.NRGBA, len(tc.indices))
			for i, v := range tc.indices {
				if v == 1 {
					want[i] = color.NRGBA{R: 255, A: 255}
				} else {
					want[i] = color.NRGBA{G: 255, A: 255}
				}
			}
			assertPixels(t, infoBMP(tc.width, 1, tc.depth, 0, 40, nil, palette, tc.pixels), tc.width, 1, want)
		})
	}
}
