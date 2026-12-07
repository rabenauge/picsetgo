package dds

import (
	"bytes"
	"image/color"
	"testing"
)

func TestBC4AndBC5(t *testing.T) {
	redBlock := []byte{210, 80, 8, 0, 0, 0, 0, 0} // two first pixels select endpoints 0 and 1
	greenBlock := []byte{0x81, 0x7f, 8, 0, 0, 0, 0, 0}
	for _, tc := range []struct {
		name string
		data []byte
		want [2]color.NRGBA
	}{
		{"ATI1", buildAlphaDDS("ATI1", 2, 1, redBlock), [2]color.NRGBA{{210, 210, 210, 255}, {80, 80, 80, 255}}},
		{"BC4 SNORM", buildDX10DDS(2, 1, 81, 3, greenBlock), [2]color.NRGBA{{0, 0, 0, 255}, {255, 255, 255, 255}}},
		{"ATI2", buildAlphaDDS("ATI2", 2, 1, append(bytes.Clone(redBlock), greenBlock...)), [2]color.NRGBA{{210, 129, 0, 255}, {80, 127, 0, 255}}},
		{"BC5 SNORM", buildDX10DDS(2, 1, 84, 0, append(bytes.Clone(greenBlock), greenBlock...)), [2]color.NRGBA{{0, 0, 0, 255}, {255, 255, 0, 255}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img, err := (Decoder{}).Decode(tc.data)
			if err != nil {
				t.Fatal(err)
			}
			for x, want := range tc.want {
				if got := img.At(x, 0); got != want {
					t.Errorf("pixel %d = %v, want %v", x, got, want)
				}
			}
			cfg, err := DecodeConfig(bytes.NewReader(tc.data))
			if err != nil || cfg.ColorModel != color.NRGBAModel {
				t.Errorf("config = %v, %v", cfg, err)
			}
		})
	}
}
