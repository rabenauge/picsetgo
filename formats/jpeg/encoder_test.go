package jpeg

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	stdjpeg "image/jpeg"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestJPEGExportCompositesTransparency(t *testing.T) {
	img := image.NewNRGBA(image.Rect(3, 4, 11, 12))
	img.SetNRGBA(3, 4, color.NRGBA{R: 255})
	output, err := picsetgo.ExportFormatByExtension(".jpeg")
	if err != nil || output.Format != "jpeg" || output.SupportsTransparency || output.MaxBitDepth != 8 {
		t.Fatalf("JPEG format info: %+v %v", output, err)
	}
	data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: img}, output.Format, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := stdjpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if result.Bounds() != image.Rect(0, 0, 8, 8) {
		t.Fatalf("decoded bounds = %v", result.Bounds())
	}
	for _, p := range []image.Point{{0, 0}, {7, 7}} {
		if got := color.RGBAModel.Convert(result.At(p.X, p.Y)); got != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
			t.Errorf("pixel at %v = %v, want white", p, got)
		}
	}
}

func TestJPEGExportQuality(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 16, 16))
	for i := range src.Pix {
		src.Pix[i] = byte(i * 19)
	}
	img := &picsetgo.Image{Image: src}
	encode := func(quality int) ([]byte, error) {
		return picsetgo.EncodeBytes(img, "jpeg", &picsetgo.EncodeOptions{FormatOptions: &stdjpeg.Options{Quality: quality}})
	}
	low, err := encode(5)
	if err != nil {
		t.Fatal(err)
	}
	high, err := encode(95)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(low, high) {
		t.Fatal("quality did not affect exported data")
	}
	if _, err := encode(101); !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) {
		t.Errorf("invalid quality returned %v", err)
	}
}
