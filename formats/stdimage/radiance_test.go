package stdimage_test

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	_ "github.com/rabenauge/picsetgo/formats/stdimage"
)

func TestRadianceRegistration(t *testing.T) {
	data := []byte("#?RGBE\r\nFORMAT=32-bit_rle_rgbe\r\n\r\n+X 1 -Y 2\r\n")
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "radiance" || cfg.Width != 1 || cfg.Height != 2 || cfg.ColorModel != color.NRGBA64Model {
		t.Fatalf("DecodeConfig = %+v, %q, %v", cfg, format, err)
	}
	data = append(data, 128, 64, 32, 131, 0, 0, 0, 0)
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil || format != "radiance" || img.Bounds() != image.Rect(0, 0, 1, 2) {
		t.Fatalf("Decode = %v, %q, %v", img, format, err)
	}
}
