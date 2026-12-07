package ico

import (
	"encoding/binary"
	"fmt"
	"image/color"
	"testing"
)

func TestRLEDIBAndMask(t *testing.T) {
	for _, depth := range []int{4, 8} {
		t.Run(fmt.Sprint(depth), func(t *testing.T) {
			compression := uint32(1)
			stream := []byte{2, 1, 0, 0, 0, 3, 1, 0, 1, 0, 0, 1}
			if depth == 4 {
				compression = 2
				stream = []byte{2, 0x11, 0, 0, 0, 3, 0x10, 0x10, 0, 1}
			}
			palette := []byte{0, 255, 0, 0, 0, 0, 255, 0}
			payload := dib(3, 2, depth, palette, stream, []byte{0, 0, 0, 0, 0x40, 0, 0, 0})
			binary.LittleEndian.PutUint32(payload[16:20], compression)
			binary.LittleEndian.PutUint32(payload[20:24], uint32(len(stream)))
			decoded, err := (Decoder{}).Decode(iconEntry(3, 2, depth, payload))
			if err != nil {
				t.Fatal(err)
			}
			want := []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 0}, {R: 255, A: 255}, {R: 255, A: 255}, {R: 255, A: 255}, {G: 255, A: 255}}
			for i, c := range want {
				if got := color.NRGBAModel.Convert(decoded.Image.At(i%3, i/3)).(color.NRGBA); got != c {
					t.Fatalf("pixel %d=%v, want %v", i, got, c)
				}
			}
			// Declared stream padding must not be mistaken for the AND mask.
			padded := append(append(append([]byte(nil), payload[:40+len(palette)+len(stream)]...), 0, 0), payload[40+len(palette)+len(stream):]...)
			binary.LittleEndian.PutUint32(padded[20:24], uint32(len(stream)+2))
			decoded, err = (Decoder{}).Decode(iconEntry(3, 2, depth, padded))
			if err != nil {
				t.Fatal(err)
			}
			if _, _, _, a := decoded.Image.At(1, 0).RGBA(); a != 0 {
				t.Fatal("lost AND mask after stream padding")
			}
		})
	}
}

func TestRejectRLEWithoutSizeOrMask(t *testing.T) {
	for _, name := range []string{"zero size", "missing mask", "oversized size", "missing EOB"} {
		t.Run(name, func(t *testing.T) {
			payload := dib(1, 1, 8, []byte{0, 0, 0, 0, 0, 0, 255, 0}, []byte{1, 1, 0, 1}, []byte{0, 0, 0, 0})
			binary.LittleEndian.PutUint32(payload[16:20], 1)
			binary.LittleEndian.PutUint32(payload[20:24], 4)
			switch name {
			case "zero size":
				binary.LittleEndian.PutUint32(payload[20:24], 0)
			case "missing mask":
				payload = payload[:len(payload)-4]
			case "oversized size":
				binary.LittleEndian.PutUint32(payload[20:24], 0xffffffff)
			case "missing EOB":
				binary.LittleEndian.PutUint32(payload[20:24], 2)
			}
			if _, err := (Decoder{}).Decode(iconEntry(1, 1, 8, payload)); err == nil {
				t.Fatal("accepted invalid compressed icon")
			}
		})
	}
}
