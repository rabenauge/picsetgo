package sixel

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestSixelManyBandsAndBlankRepeatThroughPNG(t *testing.T) {
	body := "#1;2;100;0;0@" + strings.Repeat("-", 17) + "#2;2;0;0;100!2?A"
	data := []byte("\x1bPq" + body + "\x1b\\")
	original := bytes.Clone(data)
	decoded, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds() != image.Rect(0, 0, 3, 108) {
		t.Fatalf("bounds = %v, want 3x108", decoded.Bounds())
	}
	encoded, err := picsetgo.EncodePNG(decoded)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	for stage, img := range map[string]image.Image{"decoded": decoded.Image, "PNG": exported} {
		for y := 0; y < 108; y++ {
			for x := 0; x < 3; x++ {
				want := color.NRGBA{}
				if x == 0 && y == 0 {
					want = color.NRGBA{R: 255, A: 255}
				}
				if x == 2 && y == 103 {
					want = color.NRGBA{B: 255, A: 255}
				}
				if got := color.NRGBAModel.Convert(img.At(x, y)); got != want {
					t.Fatalf("%s pixel(%d,%d) = %v, want %v", stage, x, y, got, want)
				}
			}
		}
	}
	if !bytes.Equal(data, original) {
		t.Fatal("decode or export changed input")
	}
}

func TestSixelRejectsLargeRepeatAfterManyBands(t *testing.T) {
	// 17,000 columns by 1,001 bands would exceed the 100-million-pixel
	// limit. The decoder must reject it before expanding the repeat.
	data := []byte("\x1bPq" + strings.Repeat("-", 1000) + "!17000@\x1b\\")
	original := bytes.Clone(data)
	img, err := (Decoder{}).Decode(data)
	if err == nil || img != nil || !strings.Contains(err.Error(), "pixel limit") {
		t.Fatalf("Decode = (%v, %v), want pixel-limit error", img, err)
	}
	if !bytes.Equal(data, original) {
		t.Fatal("failed decode changed input")
	}
}
