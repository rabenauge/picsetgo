package gif

import (
	"bytes"
	"image"
	"image/color"
	stdgif "image/gif"
	"os"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestDecodeGIF(t *testing.T) {
	pal := color.Palette{color.Black, color.White}
	src := image.NewPaletted(image.Rect(0, 0, 2, 1), pal)
	src.SetColorIndex(0, 0, 1)

	var buf bytes.Buffer
	if err := stdgif.Encode(&buf, src, nil); err != nil {
		t.Fatal(err)
	}

	img, err := Decoder{}.Decode(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "gif" {
		t.Fatalf("format = %q", img.Format)
	}
	if img.Bounds().Dx() != 2 || img.Bounds().Dy() != 1 {
		t.Fatalf("bounds = %v", img.Bounds())
	}
	if len(img.Frames) != 1 {
		t.Fatalf("frames = %d, want 1", len(img.Frames))
	}
	if len(img.Warnings) != 0 {
		t.Fatalf("warnings = %v, want none", img.Warnings)
	}
}

func TestDecodeAnimatedGIF(t *testing.T) {
	pal := color.Palette{color.Black, color.White}
	frame0 := image.NewPaletted(image.Rect(0, 0, 1, 1), pal)
	frame1 := image.NewPaletted(image.Rect(0, 0, 1, 1), pal)
	frame1.SetColorIndex(0, 0, 1)

	var buf bytes.Buffer
	if err := stdgif.EncodeAll(&buf, &stdgif.GIF{
		Image: []*image.Paletted{frame0, frame1},
		Delay: []int{5, 7},
	}); err != nil {
		t.Fatal(err)
	}

	img, err := Decoder{}.Decode(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(img.Frames) != 2 {
		t.Fatalf("frames = %d, want 2", len(img.Frames))
	}
	if img.Frames[0].Delay != 5 || img.Frames[1].Delay != 7 {
		t.Fatalf("delays = %#v", []int{img.Frames[0].Delay, img.Frames[1].Delay})
	}
}

func TestDecodeGIFWithTrailingImageDataWarning(t *testing.T) {
	data, err := os.ReadFile("../../testimgs/gif/BYTELOCK.GIF")
	if err != nil {
		t.Fatal(err)
	}

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "gif" {
		t.Fatalf("format = %q", img.Format)
	}
	if img.Bounds().Dx() != 320 || img.Bounds().Dy() != 200 {
		t.Fatalf("bounds = %v", img.Bounds())
	}
	if len(img.Frames) != 1 {
		t.Fatalf("frames = %d, want 1", len(img.Frames))
	}
	if len(img.Warnings) != 1 || img.Warnings[0] != "gif: ignored trailing image data after complete frame" {
		t.Fatalf("warnings = %v", img.Warnings)
	}
	if encoded, err := picsetgo.EncodePNG(img); err != nil || len(encoded) == 0 {
		t.Fatalf("EncodePNG len=%d err=%v", len(encoded), err)
	}
}
