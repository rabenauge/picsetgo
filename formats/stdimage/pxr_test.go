package stdimage_test

import (
	"bytes"
	"image"
	"testing"

	_ "github.com/rabenauge/picsetgo/formats/stdimage"
	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestPXR(t *testing.T) {
	b := testfixture.PXR()
	cfg, name, err := image.DecodeConfig(bytes.NewReader(b[:512]))
	if err != nil || name != "pxr" || cfg.Width != 2 || cfg.Height != 2 {
		t.Fatal(cfg, name, err)
	}
	img, name, err := image.Decode(bytes.NewReader(b))
	if err != nil || name != "pxr" || img.Bounds() != image.Rect(0, 0, 2, 2) {
		t.Fatal(name, err)
	}
}
