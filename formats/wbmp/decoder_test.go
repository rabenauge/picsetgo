package wbmp_test

import (
	"bytes"
	"image"
	"image/color"
	"testing"
	"testing/iotest"

	"github.com/rabenauge/picsetgo/formats/wbmp"
)

func TestDecodeReadsRowsMostSignificantBitFirst(t *testing.T) {
	// The 10-pixel rows each occupy two bytes, with six unused bits.
	data := []byte{0, 0, 10, 2, 0x81, 0x40, 0x40, 0x80}
	img, err := wbmp.Decode(iotest.OneByteReader(bytes.NewReader(data)))
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds(); got != image.Rect(0, 0, 10, 2) {
		t.Fatalf("bounds = %v", got)
	}
	for y, row := range []string{"1000000101", "0100000010"} {
		for x := range row {
			want := color.Gray{Y: (row[x] - '0') * 255}
			if got := color.GrayModel.Convert(img.At(x, y)); got != want {
				t.Errorf("pixel (%d, %d) = %v, want %v", x, y, got, want)
			}
		}
	}
}

func TestDecodeConfigReadsMultiByteDimensions(t *testing.T) {
	reader := bytes.NewBuffer([]byte{0, 0, 0x81, 0x02, 0x82, 0x01, 0xff})
	cfg, err := wbmp.DecodeConfig(reader)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 130 || cfg.Height != 257 || cfg.ColorModel != color.GrayModel {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if !bytes.Equal(reader.Bytes(), []byte{0xff}) {
		t.Fatalf("expected first raster byte to remain unread, got %x", reader.Bytes())
	}
}

func TestRejectsInvalidWBMP(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"unsupported type", []byte{1, 0, 1, 1, 0x80}},
		{"extension header", []byte{0, 0x80, 1, 1, 0x80}},
		{"zero dimension", []byte{0, 0, 0, 1}},
		{"truncated dimension", []byte{0, 0, 0x81}},
		{"overlong dimension", []byte{0, 0, 0x80, 1, 1, 0x80}},
		{"overflowing dimension", []byte{0, 0, 0x90, 0x80, 0x80, 0x80, 0, 1}},
		{"pixel limit", []byte{0, 0, 0xce, 0x10, 0xce, 0x11}},
		{"missing raster byte", []byte{0, 0, 10, 1, 0xff}},
		{"extra raster byte", []byte{0, 0, 1, 1, 0x80, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			decoder := wbmp.Decoder{}
			if decoder.Match(tc.data) {
				t.Fatal("invalid WBMP matched")
			}
			if img, err := decoder.Decode(tc.data); img != nil || err == nil {
				t.Fatalf("Decode returned %v, %v", img, err)
			}
		})
	}
}
