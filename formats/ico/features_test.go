package ico

import (
	"encoding/binary"
	"fmt"
	"image/color"
	"testing"
)

func assertIconPixel(t *testing.T, data []byte, want color.NRGBA) {
	t.Helper()
	decoded, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(decoded.Image.At(0, 0)).(color.NRGBA); got != want {
		t.Fatalf("pixel = %v, want %v", got, want)
	}
}

func multiIcon(entries ...[]byte) []byte {
	b := make([]byte, 6+16*len(entries))
	binary.LittleEndian.PutUint16(b[2:4], 1)
	binary.LittleEndian.PutUint16(b[4:6], uint16(len(entries)))
	for i, e := range entries {
		dir := b[6+i*16 : 6+(i+1)*16]
		copy(dir, e[6:22])
		binary.LittleEndian.PutUint32(dir[12:16], uint32(len(b)))
		b = append(b, e[22:]...)
	}
	return b
}

func TestDIBDirectColorRegressions(t *testing.T) {
	for _, tc := range []struct {
		name         string
		depth        int
		pixels, mask []byte
		want         color.NRGBA
	}{
		{"555", 16, []byte{0, 0x7c, 0, 0}, []byte{0, 0, 0, 0}, color.NRGBA{R: 255, A: 255}},
		{"24", 24, []byte{12, 34, 56, 0xee}, []byte{0, 0, 0, 0}, color.NRGBA{R: 56, G: 34, B: 12, A: 255}},
		{"32 no mask", 32, []byte{12, 34, 56, 128}, nil, color.NRGBA{R: 56, G: 34, B: 12, A: 128}},
		{"32 zero alpha no mask", 32, []byte{12, 34, 56, 0}, nil, color.NRGBA{R: 56, G: 34, B: 12, A: 255}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertIconPixel(t, iconEntry(1, 1, tc.depth, dib(1, 1, tc.depth, nil, tc.pixels, tc.mask)), tc.want)
		})
	}
}

func TestEntryDepthPreferenceAndStableOrder(t *testing.T) {
	red := iconEntry(1, 1, 24, dib(1, 1, 24, nil, []byte{0, 0, 255, 0}, []byte{0, 0, 0, 0}))
	green := iconEntry(1, 1, 32, dib(1, 1, 32, nil, []byte{0, 255, 0, 255}, nil))
	assertIconPixel(t, multiIcon(red, green), color.NRGBA{G: 255, A: 255})
	assertIconPixel(t, multiIcon(green, red), color.NRGBA{G: 255, A: 255})
	binary.LittleEndian.PutUint16(green[12:14], 24)
	assertIconPixel(t, multiIcon(red, green), color.NRGBA{R: 255, A: 255})
	assertIconPixel(t, multiIcon(green, red), color.NRGBA{G: 255, A: 255})
	bad := iconEntry(2, 2, 32, []byte{40, 0})
	assertIconPixel(t, multiIcon(bad, red), color.NRGBA{R: 255, A: 255})
}

func bitfieldDIB(size, depth int, compression uint32, masks []uint32, pixels, mask []byte) []byte {
	b := dib(1, 1, depth, nil, nil, nil)
	b = append(b, make([]byte, size-40)...)
	binary.LittleEndian.PutUint32(b[:4], uint32(size))
	binary.LittleEndian.PutUint32(b[16:20], compression)
	for i, m := range masks {
		if size == 40 {
			b = binary.LittleEndian.AppendUint32(b, m)
		} else {
			binary.LittleEndian.PutUint32(b[40+i*4:], m)
		}
	}
	b = append(b, pixels...)
	return append(b, mask...)
}

func TestDIBBitfields(t *testing.T) {
	for _, size := range []int{40, 52, 56, 108, 124} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			b := bitfieldDIB(size, 16, 3, []uint32{0xf800, 0x7e0, 0x1f}, []byte{0xe0, 7, 0, 0}, []byte{0, 0, 0, 0})
			assertIconPixel(t, iconEntry(1, 1, 16, b), color.NRGBA{G: 255, A: 255})
		})
	}
	for _, tc := range []struct {
		name        string
		size, depth int
		compression uint32
		masks       []uint32
		pixel, mask []byte
		want        color.NRGBA
	}{
		{"32 RGB", 40, 32, 3, []uint32{0xff, 0xff00, 0xff0000}, []byte{12, 34, 56, 0}, nil, color.NRGBA{R: 12, G: 34, B: 56, A: 255}},
		{"16 alpha", 40, 16, 6, []uint32{0xf00, 0xf0, 0xf, 0xf000}, []byte{0x24, 0x88, 0, 0}, []byte{0, 0, 0, 0}, color.NRGBA{R: 136, G: 34, B: 68, A: 136}},
		{"32 alpha", 40, 32, 6, []uint32{0xff, 0xff00, 0xff0000, 0xff000000}, []byte{12, 34, 56, 128}, nil, color.NRGBA{R: 12, G: 34, B: 56, A: 128}},
		{"32 explicit zero alpha", 56, 32, 3, []uint32{0xff, 0xff00, 0xff0000, 0xff000000}, []byte{12, 34, 56, 0}, nil, color.NRGBA{R: 12, G: 34, B: 56, A: 0}},
		{"32 alpha AND", 124, 32, 6, []uint32{0xff, 0xff00, 0xff0000, 0xff000000}, []byte{12, 34, 56, 128}, []byte{0x80, 0, 0, 0}, color.NRGBA{R: 12, G: 34, B: 56, A: 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertIconPixel(t, iconEntry(1, 1, tc.depth, bitfieldDIB(tc.size, tc.depth, tc.compression, tc.masks, tc.pixel, tc.mask)), tc.want)
		})
	}
}

func TestRejectNegativeOrUndoubledHeight(t *testing.T) {
	for _, height := range []int32{-4, -2, 1, 2, 3, 0, -2147483648} {
		t.Run(fmt.Sprint(height), func(t *testing.T) {
			payload := dib(1, 2, 24, nil, []byte{0, 255, 0, 0, 0, 0, 255, 0}, make([]byte, 8))
			binary.LittleEndian.PutUint32(payload[8:12], uint32(height))
			if _, err := (Decoder{}).Decode(iconEntry(1, 2, 24, payload)); err == nil {
				t.Fatal("accepted invalid icon height")
			}
		})
	}
}

func TestDIB24OrientationAndMask(t *testing.T) {
	payload := dib(1, 2, 24, nil, []byte{0, 255, 0, 0xee, 0, 0, 255, 0xee}, []byte{0x80, 0, 0, 0, 0, 0, 0, 0})
	decoded, err := (Decoder{}).Decode(iconEntry(1, 2, 24, payload))
	if err != nil {
		t.Fatal(err)
	}
	for y, want := range []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 0}} {
		if got := color.NRGBAModel.Convert(decoded.Image.At(0, y)).(color.NRGBA); got != want {
			t.Fatalf("row%d=%v, want %v", y, got, want)
		}
	}
}
