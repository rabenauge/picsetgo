package ico

import "testing"

func FuzzDecode(f *testing.F) {
	f.Add(iconEntry(1, 1, 24, dib(1, 1, 24, nil, []byte{12, 34, 56, 0}, make([]byte, 4))))
	f.Add(iconEntry(1, 1, 32, dib(1, 1, 32, nil, []byte{12, 34, 56, 128}, nil)))
	f.Add(iconEntry(1, 1, 16, bitfieldDIB(40, 16, 3, []uint32{0xf800, 0x7e0, 0x1f}, []byte{0xe0, 7, 0, 0}, make([]byte, 4))))
	f.Add(iconEntry(1, 1, 32, bitfieldDIB(56, 32, 6, []uint32{0xff, 0xff00, 0xff0000, 0xff000000}, []byte{12, 34, 56, 128}, nil)))
	f.Add([]byte{0, 0, 1, 0, 1, 0})
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 65536 {
			t.Skip()
		}
		decoded, err := (Decoder{}).Decode(b)
		if err != nil {
			return
		}
		if decoded == nil || decoded.Image == nil || decoded.Bounds().Empty() {
			t.Fatal("invalid successful decode")
		}
		decoded.Image.At(0, 0).RGBA()
		decoded.Image.At(decoded.Bounds().Max.X-1, decoded.Bounds().Max.Y-1).RGBA()
	})
}
