package qoi

import (
	"encoding/binary"
	"image"
	"image/color"
	"testing"
)

func qoiFile(width, height int, chunks ...byte) []byte {
	b := make([]byte, 14)
	copy(b, "qoif")
	binary.BigEndian.PutUint32(b[4:8], uint32(width))
	binary.BigEndian.PutUint32(b[8:12], uint32(height))
	b[12] = 4
	b = append(b, chunks...)
	return append(b, 0, 0, 0, 0, 0, 0, 0, 1)
}

func TestQOIOpcodesAndCache(t *testing.T) {
	for _, tc := range []struct {
		name   string
		chunks []byte
		want   []color.NRGBA
	}{
		{"initial index is transparent", []byte{0}, []color.NRGBA{{}}},
		{"initial run is opaque and populates cache", []byte{0xc0, 0xfe, 10, 20, 30, 53}, []color.NRGBA{{A: 255}, {R: 10, G: 20, B: 30, A: 255}, {A: 255}}},
		{"diff luma run index preserve alpha", []byte{0xff, 10, 20, 30, 128, 0x72, 0xa5, 0x5a, 0xc1, 20}, []color.NRGBA{{10, 20, 30, 128}, {11, 18, 30, 128}, {13, 23, 37, 128}, {13, 23, 37, 128}, {13, 23, 37, 128}, {10, 20, 30, 128}}},
		{"diff wraps channels", []byte{0x40, 0x7f, 0x7f}, []color.NRGBA{{254, 254, 254, 255}, {255, 255, 255, 255}, {0, 0, 0, 255}}},
		{"luma wraps channels", []byte{0x80, 0x00}, []color.NRGBA{{216, 224, 216, 255}}},
		{"hash collision overwrites entry", []byte{0xff, 1, 2, 3, 4, 0xff, 65, 2, 3, 4, 14}, []color.NRGBA{{1, 2, 3, 4}, {65, 2, 3, 4}, {65, 2, 3, 4}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := (Decoder{}).Decode(qoiFile(len(tc.want), 1, tc.chunks...))
			if err != nil {
				t.Fatal(err)
			}
			if got.Bounds() != image.Rect(0, 0, len(tc.want), 1) {
				t.Fatalf("bounds=%v", got.Bounds())
			}
			for x, want := range tc.want {
				if pixel := color.NRGBAModel.Convert(got.Image.At(x, 0)); pixel != want {
					t.Fatalf("pixel%d=%v want %v", x, pixel, want)
				}
			}
		})
	}
}

func TestQOIMaximumRunAcrossRows(t *testing.T) {
	img, err := (Decoder{}).Decode(qoiFile(31, 2, 0xfd))
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 2; y++ {
		for x := 0; x < 31; x++ {
			if got := color.NRGBAModel.Convert(img.Image.At(x, y)); got != (color.NRGBA{A: 255}) {
				t.Fatalf("pixel(%d,%d)=%v", x, y, got)
			}
		}
	}
}

func TestQOIRunPreservesRGBAAcrossRows(t *testing.T) {
	data := qoiFile(3, 2, 0xff, 1, 2, 3, 4, 0xc2, 0xff, 10, 20, 30, 0, 0xfe, 40, 50, 60)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []color.NRGBA{{1, 2, 3, 4}, {1, 2, 3, 4}, {1, 2, 3, 4}, {1, 2, 3, 4}, {10, 20, 30, 0}, {40, 50, 60, 0}} {
		x, y := i%3, i/3
		if got := img.At(x, y); got != want {
			t.Fatalf("pixel(%d,%d) = %v, want %v", x, y, got, want)
		}
	}
}

func TestQOIRejectsMalformedData(t *testing.T) {
	valid := qoiFile(1, 1, 0xff, 10, 20, 30, 128)
	for n := 0; n < len(valid); n++ {
		if _, err := (Decoder{}).Decode(valid[:n]); err == nil {
			t.Fatalf("accepted truncation at %d", n)
		}
	}
	for name, b := range map[string][]byte{
		"run overrun":        qoiFile(1, 1, 0xc1),
		"missing RGB bytes":  qoiFile(1, 1, 0xfe),
		"missing RGBA bytes": qoiFile(1, 1, 0xff),
		"missing luma byte":  qoiFile(1, 1, 0x80),
		"zero width":         qoiFile(0, 1, 0xc0),
		"extra data":         append(append([]byte(nil), valid...), 0),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := (Decoder{}).Decode(b); err == nil {
				t.Fatal("accepted invalid QOI")
			}
		})
	}
	for _, offset := range []int{12, 13, len(valid) - 1} {
		b := append([]byte(nil), valid...)
		b[offset] = 2
		if _, err := (Decoder{}).Decode(b); err == nil {
			t.Fatalf("accepted invalid field at %d", offset)
		}
	}
}
