package stdimage_test

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"testing"
)

func TestJPEGXLStandardRegistration(t *testing.T) {
	for _, tc := range []struct {
		name  string
		model color.Model
	}{
		{"rgba8.jxl", color.NRGBAModel},
		{"gray16.jxl", color.Gray16Model},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := os.ReadFile("../jpegxl/testdata/" + tc.name)
			if err != nil {
				t.Fatal(err)
			}
			cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
			if err != nil || format != "jpegxl" || cfg != (image.Config{ColorModel: tc.model, Width: 51, Height: 41}) {
				t.Fatalf("image.DecodeConfig = %+v %q, %v", cfg, format, err)
			}
			img, format, err := image.Decode(bytes.NewReader(data))
			if err != nil || format != "jpegxl" || img.Bounds() != image.Rect(0, 0, 51, 41) || img.ColorModel() != tc.model {
				t.Fatalf("image.Decode = %T %q, %v", img, format, err)
			}
		})
	}
}
