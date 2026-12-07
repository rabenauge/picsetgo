package stdimage_test

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestStandardKTX2Registration(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 5, 3))
	want := color.NRGBA{R: 230, G: 120, B: 10, A: 128}
	src.SetNRGBA(4, 2, want)
	data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, "ktx2", nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "ktx2" || cfg.Width != 5 || cfg.Height != 3 || cfg.ColorModel != color.NRGBAModel {
		t.Fatalf("DecodeConfig()=%+v, format=%q, err=%v", cfg, format, err)
	}
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil || format != "ktx2" {
		t.Fatalf("Decode() format=%q, err=%v", format, err)
	}
	if got := img.At(4, 2); got != want {
		t.Fatalf("pixel=%v, want %v", got, want)
	}
}
