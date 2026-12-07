package sixel

import (
	"bytes"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestEncodeRasterAndTransparency(t *testing.T) {
	img := image.NewNRGBA(image.Rect(5, 10, 305, 17))
	red := color.NRGBA{R: 255, A: 255}
	blue := color.NRGBA{B: 255, A: 255}
	for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
		img.SetNRGBA(x, 10, red)
	}
	img.SetNRGBA(7, 12, color.NRGBA{G: 255, A: 127})
	img.SetNRGBA(299, 16, color.NRGBA{B: 255, A: 128})

	var w bytes.Buffer
	if err := Encode(&w, img); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(w.String(), "\x1bP0;1;0q\"1;1;300;7") || !strings.HasSuffix(w.String(), "\x1b\\") {
		t.Fatalf("invalid Sixel framing: %q", w.String())
	}
	if !strings.Contains(w.String(), "!255@") {
		t.Fatal("long solid run was not compressed")
	}
	decoded, err := picsetgo.Decode(w.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Format != "sixel" || decoded.Bounds() != image.Rect(0, 0, 300, 7) {
		t.Fatalf("decoded format %s bounds %v", decoded.Format, decoded.Bounds())
	}
	for _, tc := range []struct {
		x, y int
		want color.NRGBA
	}{
		{299, 0, red},
		{2, 2, color.NRGBA{}},
		{294, 6, blue},
		{299, 6, color.NRGBA{}},
	} {
		if got := color.NRGBAModel.Convert(decoded.At(tc.x, tc.y)); got != tc.want {
			t.Errorf("pixel (%d,%d) = %v, want %v", tc.x, tc.y, got, tc.want)
		}
	}
}

func TestRegisteredSixelExportKeepsEmptyBands(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 13))
	data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: img}, "sixel", nil)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds() != img.Bounds() || decoded.At(2, 12) != (color.NRGBA{}) {
		t.Fatalf("unexpected transparent canvas %v %v", decoded.Bounds(), decoded.At(2, 12))
	}
}

func TestEncodeQuantizesPhotographicPalette(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 48))
	for y := range 48 {
		for x := range 64 {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(4 * x), G: uint8(5 * y), B: uint8(3 * (x + y) % 256), A: 255})
		}
	}
	var first, second bytes.Buffer
	for _, w := range []*bytes.Buffer{&first, &second} {
		if err := Encode(w, img); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Fatal("Sixel output differed between calls")
	}
	decoded, err := picsetgo.Decode(first.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	colors := make(map[color.NRGBA]struct{})
	for y := range 48 {
		for x := range 64 {
			c := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
			if c.A != 255 {
				t.Fatalf("opaque pixel (%d,%d) became transparent", x, y)
			}
			colors[c] = struct{}{}
		}
	}
	if len(colors) < 32 || len(colors) > maxColors {
		t.Fatalf("unexpected palette size %d", len(colors))
	}
}
