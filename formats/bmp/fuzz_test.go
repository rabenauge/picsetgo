package bmp

import (
	"encoding/binary"
	"image"
	"testing"
)

func FuzzDecode(f *testing.F) {
	f.Add(infoBMP(1, 1, 24, 0, 40, nil, nil, []byte{12, 34, 56, 0}))
	f.Add(infoBMP(1, -1, 16, 3, 40, []uint32{0xf800, 0x7e0, 0x1f}, nil, []byte{0xe0, 7, 0, 0}))
	f.Add(infoBMP(1, 1, 32, 6, 56, []uint32{0xff, 0xff00, 0xff0000, 0xff000000}, nil, []byte{12, 34, 56, 128}))
	f.Add(infoBMP(4, 1, 8, 1, 40, nil, rlePalette, []byte{0, 4, 1, 2, 3, 1, 0, 1}))
	f.Add(infoBMP(4, 1, 4, 2, 40, nil, rlePalette, []byte{0, 4, 0x12, 0x31, 0, 1}))
	f.Add(coreBMP(1, 1, 1, []byte{0, 0, 0, 255, 255, 255}, []byte{0x80, 0, 0, 0}))
	f.Add([]byte("BM"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 65536 {
			t.Skip()
		}
		// Bound allocations in the fuzz harness for highly compressed images.
		// Production dimension/overflow limits have dedicated deterministic tests.
		if len(b) >= 34 {
			compression := binary.LittleEndian.Uint32(b[30:34])
			w := int64(int32(binary.LittleEndian.Uint32(b[18:22])))
			h := int64(int32(binary.LittleEndian.Uint32(b[22:26])))
			if (compression == 1 || compression == 2) && w > 0 && h > 0 && w*h > 65536 {
				t.Skip()
			}
		}
		decoded, err := (Decoder{}).Decode(b)
		if err != nil {
			return
		}
		if decoded == nil || decoded.Image == nil || decoded.Bounds().Empty() {
			t.Fatal("invalid successful decode")
		}
		if p, ok := decoded.Image.(*image.Paletted); ok {
			for _, index := range p.Pix {
				if int(index) >= len(p.Palette) {
					t.Fatal("invalid palette index in result")
				}
			}
		}
		decoded.Image.At(0, 0).RGBA()
		decoded.Image.At(decoded.Bounds().Max.X-1, decoded.Bounds().Max.Y-1).RGBA()
	})
}
