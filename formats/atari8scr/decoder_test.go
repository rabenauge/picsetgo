package atari8scr

import (
	"crypto/sha256"
	"fmt"
	"image/color"
	"os"
	"testing"
)

func TestDecodeATASCIISCRFixture(t *testing.T) {
	data, err := os.ReadFile("../../testimgs/atari8scr/ATASCII.SCR")
	if err != nil {
		t.Fatal(err)
	}

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if img.Format != "atari8-scr" {
		t.Fatalf("format = %q, want atari8-scr", img.Format)
	}
	if got := img.Bounds(); got.Dx() != 320 || got.Dy() != 192 {
		t.Fatalf("bounds = %v, want 320x192", got)
	}
	if got := img.Meta["mode"]; got != "atari-8bit-graphics-0" {
		t.Fatalf("mode = %v, want atari-8bit-graphics-0", got)
	}
	if got := img.Meta["defaultColors"]; got != true {
		t.Fatalf("defaultColors = %v, want true", got)
	}

	pixels := make([]byte, 0, 320*192)
	for y := 0; y < 192; y++ {
		for x := 0; x < 320; x++ {
			c := color.NRGBAModel.Convert(img.Image.At(x, y)).(color.NRGBA)
			if c.R == 0 && c.G == 0 && c.B == 0 {
				pixels = append(pixels, 0)
			} else {
				pixels = append(pixels, 255)
			}
		}
	}
	if got, want := fmt.Sprintf("%x", sha256.Sum256(pixels)), "3b323dd3d4794fe1bf3fd906a9207f0c5b0e2205ac7c268f89ee31e006bbe6aa"; got != want {
		t.Fatalf("pixel hash = %s, want %s", got, want)
	}
}

func TestDecodeInverseVideo(t *testing.T) {
	data := make([]byte, screenSize)
	data[0] = 0x80 // inverse of blank character 0

	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if got := img.Image.At(0, 0); got != atariPalette()[1] {
		t.Fatalf("inverse pixel = %#v, want %#v", got, atariPalette()[1])
	}
	if got := img.Image.At(8, 0); got != atariPalette()[0] {
		t.Fatalf("normal blank pixel = %#v, want %#v", got, atariPalette()[0])
	}
	if got := img.Meta["inverseVideo"]; got != true {
		t.Fatalf("inverseVideo = %v, want true", got)
	}
}

func TestDecodeRejectsWrongSize(t *testing.T) {
	if (Decoder{}).Match(make([]byte, screenSize-1)) {
		t.Fatal("Match accepted short data")
	}
	if _, err := (Decoder{}).Decode(make([]byte, screenSize-1)); err == nil {
		t.Fatal("Decode accepted short data")
	}
}

func BenchmarkDecodeATASCII(b *testing.B) {
	data, err := os.ReadFile("../../testimgs/atari8scr/ATASCII.SCR")
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := (Decoder{}).Decode(data); err != nil {
			b.Fatal(err)
		}
	}
}
