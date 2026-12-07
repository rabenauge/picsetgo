package tim

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func FuzzDecode(f *testing.F) {
	f.Add([]byte{0x10, 0, 0, 0})
	f.Add(file(2, block(0, 0, 2, 1, words(0, 0x8000))))
	f.Add(file(3, block(0, 0, 2, 2, []byte{1, 2, 3, 0, 4, 5, 6, 0})))
	for _, mode := range []uint32{0, 1} {
		entries := 16
		if mode == 1 {
			entries = 256
		}
		palette := make([]uint16, entries)
		palette[1] = 0x83e0
		f.Add(file(mode|8, block(0, 0, uint16(entries), 1, words(palette...)), block(0, 0, 1, 1, []byte{1, 0})))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 65536 {
			t.Skip()
		}
		// Bound allocations independently of production limits. Even four-bit
		// output must fit 4096 pixels. Palette decoding allocates at most 256
		// entries; its input rectangle remains a slice of the fuzz bytes.
		offset := 8
		if len(data) >= 12 && binary.LittleEndian.Uint32(data[4:8])&8 != 0 {
			n := uint64(binary.LittleEndian.Uint32(data[8:12]))
			if n > uint64(len(data)-8) {
				return
			}
			offset += int(n)
		}
		if len(data)-offset >= 12 {
			w := uint64(binary.LittleEndian.Uint16(data[offset+8 : offset+10]))
			h := uint64(binary.LittleEndian.Uint16(data[offset+10 : offset+12]))
			if w*h*4 > 4096 {
				t.Skip()
			}
		}
		before := bytes.Clone(data)
		decoded, err := (Decoder{}).Decode(data)
		if !bytes.Equal(data, before) {
			t.Fatal("Decode modified input")
		}
		if err != nil {
			if decoded != nil {
				t.Fatal("non-nil image on error")
			}
			return
		}
		if decoded == nil || decoded.Image == nil || decoded.Format != "tim" || decoded.Bounds().Empty() {
			t.Fatal("invalid successful decode")
		}
		encoded, err := picsetgo.EncodePNG(decoded)
		if err != nil {
			t.Fatal(err)
		}
		out, err := png.Decode(bytes.NewReader(encoded))
		if err != nil {
			t.Fatal(err)
		}
		if out.Bounds() != decoded.Bounds() {
			t.Fatal("PNG changed dimensions")
		}
		for y := 0; y < out.Bounds().Dy(); y++ {
			for x := 0; x < out.Bounds().Dx(); x++ {
				if got, want := color.NRGBAModel.Convert(out.At(x, y)), color.NRGBAModel.Convert(decoded.Image.At(x, y)); got != want {
					t.Fatalf("PNG changed pixel(%d,%d): %v -> %v", x, y, want, got)
				}
			}
		}
	})
}
