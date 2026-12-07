package bmp

import (
	"encoding/binary"
	"fmt"
	"image/color"
	"testing"
)

func coreBMP(width, height, depth int, palette, pixels []byte) []byte {
	h := make([]byte, 12)
	binary.LittleEndian.PutUint32(h[:4], 12)
	binary.LittleEndian.PutUint16(h[4:6], uint16(width))
	binary.LittleEndian.PutUint16(h[6:8], uint16(height))
	binary.LittleEndian.PutUint16(h[8:10], 1)
	binary.LittleEndian.PutUint16(h[10:12], uint16(depth))
	return bmpFile(append(h, palette...), pixels)
}

func TestCOREHeader(t *testing.T) {
	for _, depth := range []int{1, 4, 8, 24} {
		t.Run(fmt.Sprint(depth), func(t *testing.T) {
			var palette []byte
			pixels := []byte{0, 255, 0, 0xee, 0, 0, 255, 0xee}
			if depth <= 8 {
				palette = make([]byte, 3*(1<<depth))
				copy(palette, []byte{0, 255, 0, 0, 0, 255})
				pixels = []byte{0, 0xee, 0xee, 0xee, byte(1 << (8 - depth)), 0xee, 0xee, 0xee}
			}
			b := coreBMP(1, 2, depth, palette, pixels)
			assertPixels(t, b, 1, 2, []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 255}})
			// Keep tiny, valid CORE files below the former 54-byte minimum.
			if (depth == 1 || depth == 24) && len(b) >= 54 {
				t.Fatal("fixture should exercise small CORE BMP")
			}
		})
	}
}

func TestCORE24MinimalFile(t *testing.T) {
	b := coreBMP(1, 1, 24, nil, []byte{12, 34, 56, 0})
	if len(b) != 30 {
		t.Fatal("expected 30-byte BMP")
	}
	assertPixels(t, b, 1, 1, []color.NRGBA{{R: 56, G: 34, B: 12, A: 255}})
}

func TestRejectMalformedCORE(t *testing.T) {
	for _, name := range []string{"planes", "zero width", "zero height", "16 bit", "32 bit", "palette overlaps pixels", "short palette"} {
		t.Run(name, func(t *testing.T) {
			b := coreBMP(1, 1, 1, []byte{0, 0, 0, 255, 255, 255}, []byte{0, 0, 0, 0})
			switch name {
			case "planes":
				binary.LittleEndian.PutUint16(b[22:24], 2)
			case "zero width":
				binary.LittleEndian.PutUint16(b[18:20], 0)
			case "zero height":
				binary.LittleEndian.PutUint16(b[20:22], 0)
			case "16 bit":
				binary.LittleEndian.PutUint16(b[24:26], 16)
			case "32 bit":
				binary.LittleEndian.PutUint16(b[24:26], 32)
			case "palette overlaps pixels":
				binary.LittleEndian.PutUint32(b[10:14], 26)
			case "short palette":
				b = b[:30]
				binary.LittleEndian.PutUint32(b[10:14], 30)
			}
			if _, err := (Decoder{}).Decode(b); err == nil {
				t.Fatal("accepted invalid CORE BMP")
			}
		})
	}
}
