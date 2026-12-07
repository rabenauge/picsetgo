package jpeg_test

import (
	"bytes"
	"image"
	"image/color"
	stdjpeg "image/jpeg"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/jpeg"
)

func TestImportJPEGBySignature(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 3, 2))
	for i := range src.Pix {
		src.Pix[i] = 128
	}
	var encoded bytes.Buffer
	if err := stdjpeg.Encode(&encoded, src, nil); err != nil {
		t.Fatal(err)
	}
	img, err := picsetgo.DecodeBySignature(encoded.Bytes())
	if err != nil || img == nil {
		t.Fatalf("JPEG signature decode = %v, %v", img, err)
	}
	if img.Format != "jpeg" || img.Bounds() != src.Bounds() || img.At(2, 1) != (color.Gray{Y: 128}) {
		t.Fatalf("format %s, bounds %v, pixel %v", img.Format, img.Bounds(), img.At(2, 1))
	}
}
