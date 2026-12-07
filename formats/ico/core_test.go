package ico

import (
	"encoding/binary"
	"fmt"
	"image/color"
	"testing"
)

func TestCOREDIB(t *testing.T) {
	for _, depth := range []int{1, 4, 8, 24} {
		t.Run(fmt.Sprint(depth), func(t *testing.T) {
			h := make([]byte, 12)
			binary.LittleEndian.PutUint32(h[:4], 12)
			binary.LittleEndian.PutUint16(h[4:6], 1)
			binary.LittleEndian.PutUint16(h[6:8], 4) // two XOR and two AND rows
			binary.LittleEndian.PutUint16(h[8:10], 1)
			binary.LittleEndian.PutUint16(h[10:12], uint16(depth))
			pixels := []byte{0, 255, 0, 0xee, 0, 0, 255, 0xee}
			if depth <= 8 {
				palette := make([]byte, 3*(1<<depth))
				copy(palette, []byte{0, 255, 0, 0, 0, 255})
				h = append(h, palette...)
				pixels = []byte{0, 0xee, 0xee, 0xee, byte(1 << (8 - depth)), 0xee, 0xee, 0xee}
			}
			h = append(h, pixels...)
			h = append(h, 0x80, 0, 0, 0, 0, 0, 0, 0)
			decoded, err := (Decoder{}).Decode(iconEntry(1, 2, depth, h))
			if err != nil {
				t.Fatal(err)
			}
			for y, want := range []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 0}} {
				if got := color.NRGBAModel.Convert(decoded.Image.At(0, y)).(color.NRGBA); got != want {
					t.Fatalf("row %d=%v, want %v", y, got, want)
				}
			}
			for n := 0; n < len(h); n++ {
				if _, err := (Decoder{}).Decode(iconEntry(1, 2, depth, h[:n])); err == nil {
					t.Fatalf("accepted truncation at %d", n)
				}
			}
		})
	}
}
