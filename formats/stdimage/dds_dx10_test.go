package stdimage_test

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestDDSDX10StandardImageIntegration(t *testing.T) {
	for _, tc := range []struct {
		format uint32
		alpha  uint8
	}{
		{71, 255}, {72, 255}, {74, 136}, {75, 136}, {77, 128}, {78, 128},
	} {
		data := make([]byte, 164)
		copy(data, "DDS ")
		binary.LittleEndian.PutUint32(data[4:], 124)
		binary.LittleEndian.PutUint32(data[12:], 1)
		binary.LittleEndian.PutUint32(data[16:], 1)
		binary.LittleEndian.PutUint32(data[76:], 32)
		binary.LittleEndian.PutUint32(data[80:], 4)
		copy(data[84:], "DX10")
		binary.LittleEndian.PutUint32(data[128:], tc.format)
		binary.LittleEndian.PutUint32(data[132:], 3)
		binary.LittleEndian.PutUint32(data[140:], 1)
		binary.LittleEndian.PutUint32(data[144:], 1)
		switch tc.format {
		case 71, 72:
			data = data[:156]
			data[148], data[149] = 0, 0xf8
		case 74, 75:
			data[148] = 8
			data[156], data[157] = 0, 0xf8
		case 77, 78:
			data[148] = 128
			data[156], data[157] = 0, 0xf8
		}
		cfg, name, err := image.DecodeConfig(bytes.NewReader(data[:148]))
		if err != nil || name != "dds" || cfg.Width != 1 || cfg.Height != 1 || cfg.ColorModel != color.NRGBAModel {
			t.Fatalf("format %d: config=%v name=%s error=%v", tc.format, cfg, name, err)
		}
		img, name, err := image.Decode(bytes.NewReader(data))
		if err != nil || name != "dds" {
			t.Fatalf("format %d: name=%s error=%v", tc.format, name, err)
		}
		if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{R: 255, A: tc.alpha}) {
			t.Fatalf("format %d: pixel=%v", tc.format, got)
		}
		wrapped, ok := img.(*picsetgo.Image)
		if !ok || wrapped.Meta["header"] != "DX10" || wrapped.Meta["dxgiFormat"] != tc.format {
			t.Fatalf("format %d: metadata unavailable: %v", tc.format, img)
		}
		// Standard config and decoder both reject texture arrays.
		binary.LittleEndian.PutUint32(data[140:], 2)
		if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
			t.Fatalf("format %d: config accepted array", tc.format)
		}
		if _, _, err := image.Decode(bytes.NewReader(data)); err == nil {
			t.Fatalf("format %d: decode accepted array", tc.format)
		}
	}
}
