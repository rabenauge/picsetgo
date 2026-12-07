package picsetgo

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
)

func TestEncodeGIFStatic(t *testing.T) {
	img := image.NewPaletted(image.Rect(0, 0, 1, 1), color.Palette{
		color.RGBA{0, 0, 0, 255},
		color.RGBA{255, 0, 0, 255},
	})
	img.SetColorIndex(0, 0, 1)

	data, err := EncodeGIF(&Image{Image: img, Format: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("GIF8")) {
		t.Fatalf("not a GIF: %q", data[:4])
	}
}

func TestEncodeGIFAnimated(t *testing.T) {
	pal := color.Palette{
		color.RGBA{0, 0, 0, 255},
		color.RGBA{255, 0, 0, 255},
	}
	frame0 := image.NewPaletted(image.Rect(0, 0, 1, 1), pal)
	frame1 := image.NewPaletted(image.Rect(0, 0, 1, 1), pal)
	frame1.SetColorIndex(0, 0, 1)

	data, err := EncodeGIF(&Image{
		Image: frame0,
		Frames: []AnimationFrame{
			{Image: frame0, Delay: 5},
			{Image: frame1, Delay: 5},
		},
		Format: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded.Image) != 2 {
		t.Fatalf("frame count = %d, want 2", len(decoded.Image))
	}
}
