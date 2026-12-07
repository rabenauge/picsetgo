package stdimage_test

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"testing"
)

func TestJPEGXRStandardRegistration(t *testing.T) {
	data, err := os.ReadFile("../jpegxr/testdata/gray-spatial.wdp")
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []byte{0, 1} {
		data[3] = version
		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || format != "jpegxr" || cfg.Width != 51 || cfg.Height != 41 || cfg.ColorModel != color.GrayModel {
			t.Fatalf("image.DecodeConfig version %d = %+v %q, %v", version, cfg, format, err)
		}
		img, format, err := image.Decode(bytes.NewReader(data))
		if err != nil || format != "jpegxr" || img.Bounds() != image.Rect(0, 0, 51, 41) ||
			img.At(3, 0) != (color.Gray{Y: 21}) {
			t.Fatalf("image.Decode version %d = %v %q, %v", version, img, format, err)
		}
		if _, format, err := image.Decode(bytes.NewReader(data[:8])); err == nil || format != "jpegxr" {
			t.Fatalf("image.Decode truncated version %d = %q, %v", version, format, err)
		}
	}
}
