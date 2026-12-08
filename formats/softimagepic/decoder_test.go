package softimagepic

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"os"
	"testing"
)

func pic(width, height uint16, packetData ...byte) []byte {
	header := make([]byte, 104)
	copy(header, "\x53\x80\xf6\x34\x40\x6d\x70\xa4")
	copy(header[88:], "PICT")
	binary.BigEndian.PutUint16(header[92:], width)
	binary.BigEndian.PutUint16(header[94:], height)
	binary.BigEndian.PutUint32(header[96:], 0x3f800000)
	binary.BigEndian.PutUint16(header[100:], 3)
	return append(header, packetData...)
}

func TestQtRGBA(t *testing.T) {
	// Generated from an ARGB32 QImage using Qt 6.8 and KDE's PIC writer.
	b, err := os.ReadFile("testdata/qt-rgba.pic")
	if err != nil {
		t.Fatal(err)
	}
	r := bytes.NewReader(b)
	cfg, err := DecodeConfig(r)
	if err != nil || cfg.Width != 3 || cfg.Height != 2 || cfg.ColorModel != color.NRGBAModel || r.Len() != len(b)-112 {
		t.Fatalf("config %v, %v; %d bytes left", cfg, err, r.Len())
	}
	img, err := Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []color.NRGBA{{250, 40, 9, 37}, {250, 40, 9, 37}, {11, 60, 101, 255}, {123, 44, 55, 0}, {12, 65, 123, 128}, {156, 200, 84, 255}} {
		if got := img.At(i%3, i/3); got != want {
			t.Errorf("pixel %d = %v, want %v", i, got, want)
		}
	}
}

func TestRawAndPureRLEMixedDepth(t *testing.T) {
	// G and A precede R and B in the file; the latter are two-byte samples.
	b := pic(3, 1, 1, 8, 0, 0x50, 0, 16, 1, 0xa0,
		9, 10, 11, 12, 13, 14, 2, 0x12, 0x34, 0x56, 0x78, 1, 0xab, 0xcd, 0xef, 0x01)
	cfg, err := DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.ColorModel != color.NRGBA64Model {
		t.Fatalf("config %v, %v", cfg, err)
	}
	img, err := (Decoder{}).Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	for x, want := range []color.NRGBA64{{0x1234, 0x0909, 0x5678, 0x0a0a}, {0x1234, 0x0b0b, 0x5678, 0x0c0c}, {0xabcd, 0x0d0d, 0xef01, 0x0e0e}} {
		if got := img.At(x, 0); got != want {
			t.Errorf("pixel %d = %v, want %v", x, got, want)
		}
	}
}

func TestMixedLongRun(t *testing.T) {
	b := pic(259, 1, 0, 16, 2, 0xe0, 0x80, 1, 2, 0x12, 0x34, 0x56, 0x78, 0x9a, 0xbc, 0, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66)
	img, err := (Decoder{}).Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.At(257, 0); got != (color.NRGBA64{0x1234, 0x5678, 0x9abc, 65535}) {
		t.Errorf("last repeated pixel = %v", got)
	}
	if got := img.At(258, 0); got != (color.NRGBA64{0x1122, 0x3344, 0x5566, 65535}) {
		t.Errorf("literal pixel = %v", got)
	}
}

func TestRGBARepeatWithPartialOverwrite(t *testing.T) {
	// Repeat a whole 16-bit pixel five times, then replace only blue with
	// distinct 8-bit values. The zero-alpha pixels retain their RGB samples.
	data := pic(5, 1, 1, 16, pureRLE, 0xf0, 0, 8, raw, 0x20,
		5, 0xab, 0xcd, 0x12, 0x34, 0x56, 0x78, 0, 0,
		0, 1, 2, 3, 4)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	for x := range 5 {
		want := color.NRGBA64{R: 0xabcd, G: 0x1234, B: uint16(x) * 257}
		if got := img.At(x, 0); got != want {
			t.Errorf("pixel %d = %v, want %v", x, got, want)
		}
	}
}

func TestBadHeaders(t *testing.T) {
	badMarker := pic(1, 1, 0, 8, 0, 0xe0)
	badMarker[88] = 0
	for _, b := range [][]byte{badMarker, pic(1, 1)[:80], pic(0, 1, 0, 8, 0, 0xe0), pic(65535, 65535, 0, 8, 0, 0xe0), pic(10000, 10000, 0, 16, 0, 0xe0), pic(1, 1, 1, 8, 0, 0xf0), pic(1, 1, 0, 32, 0, 0xf0), pic(1, 1, 0, 8, 3, 0xf0), pic(1, 1, 0, 8, 0, 0), pic(1, 1, 0, 8, 0, 0xe1)} {
		if _, err := DecodeConfig(bytes.NewReader(b)); err == nil {
			t.Errorf("config accepted malformed header %x", b)
		}
		if _, err := (Decoder{}).Decode(b); err == nil {
			t.Errorf("decoded malformed header %x", b)
		}
	}
}

func TestBadRaster(t *testing.T) {
	for name, payload := range map[string][]byte{
		"short raw":            {0, 8, 0, 0xe0, 1, 2, 3},
		"empty pure run":       {0, 8, 1, 0x80, 0, 1},
		"long pure run":        {0, 8, 1, 0x80, 3, 1},
		"long mixed literal":   {0, 8, 2, 0x80, 2, 1, 2, 3},
		"short repeat":         {0, 16, 2, 0x80, 129, 1},
		"empty extended run":   {0, 8, 2, 0x80, 128, 0, 0, 42},
		"short extended count": {0, 8, 2, 0x80, 128, 0},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := (Decoder{}).Decode(pic(2, 1, payload...)); err == nil {
				t.Fatal("decoded invalid scanline")
			}
		})
	}
}
