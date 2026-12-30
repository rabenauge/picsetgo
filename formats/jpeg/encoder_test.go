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

func TestJPEGStridedNRGBA(t *testing.T) {
	base := image.NewNRGBA(image.Rect(-5, -4, 25, 22))
	for i := range base.Pix {
		base.Pix[i] = byte(i*73 + i/7)
	}
	src := base.SubImage(image.Rect(-2, 1, 17, 18)).(*image.NRGBA)
	for _, opaque := range []bool{false, true} {
		var ref image.Image = whiteMatte{src}
		if opaque {
			for y := src.Rect.Min.Y; y < src.Rect.Max.Y; y++ {
				for x := src.Rect.Min.X; x < src.Rect.Max.X; x++ {
					src.Pix[src.PixOffset(x, y)+3] = 255
				}
			}
			ref = src
		}
		before := bytes.Clone(base.Pix)
		var want bytes.Buffer
		if err := stdjpeg.Encode(&want, ref, nil); err != nil {
			t.Fatal(err)
		}
		got, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, "jpeg", nil)
		if err != nil || !bytes.Equal(got, want.Bytes()) || !bytes.Equal(before, base.Pix) {
			t.Fatalf("opaque=%t: output or source changed: %v", opaque, err)
		}
	}
}

func TestAssociatedMatte(t *testing.T) {
	base := image.NewRGBA(image.Rect(-5, -4, 40, 44))
	for i := 0; i < len(base.Pix); i += 4 {
		a := byte(i / 4)
		base.Pix[i], base.Pix[i+1], base.Pix[i+2], base.Pix[i+3] = a, a/3, a/2, a
	}
	src := base.SubImage(image.Rect(3, 5, 39, 41)).(*image.RGBA)
	var want bytes.Buffer
	if err := stdjpeg.Encode(&want, whiteMatte{src}, nil); err != nil {
		t.Fatal(err)
	}
	got, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, "jpeg", nil)
	if err != nil || !bytes.Equal(got, want.Bytes()) {
		t.Fatalf("changed composite: %v", err)
	}
}
