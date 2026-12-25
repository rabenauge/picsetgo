package stdimage_test

import (
	"bytes"
	"image"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/fits"
	_ "github.com/rabenauge/picsetgo/formats/stdimage"
	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestFITS(t *testing.T) {
	data := testfixture.FITS()
	cfg, name, err := image.DecodeConfig(bytes.NewReader(data[:4*2880]))
	if err != nil || name != "fits" || cfg.Width != 2 || cfg.Height != 2 {
		t.Fatal(cfg, name, err)
	}
	img, name, err := image.Decode(bytes.NewReader(data))
	if err != nil || name != "fits" {
		t.Fatal(name, err)
	}
	if _, ok := img.(*picsetgo.Image).Image.(*fits.Image); !ok {
		t.Fatal("missing native samples")
	}
}
