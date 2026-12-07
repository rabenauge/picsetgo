package xpm

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

func xpmStrings(lines ...string) []byte {
	return []byte("/* XPM */\nstatic char * pixels[] = {\n\"" + strings.Join(lines, "\",\n\"") + "\"\n};")
}

func TestDecodeColorsAndMultiCharacterPixels(t *testing.T) {
	data := xpmStrings("3 2 3 2", ".. c None", "rr c #a3F", "bb m black c #123456", "rr..bb", "bbrr..")
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 3, 2) {
		t.Fatalf("bounds = %v", img.Bounds())
	}
	red := color.NRGBA{170, 51, 255, 255}
	blue := color.NRGBA{18, 52, 86, 255}
	for i, want := range []color.NRGBA{red, {}, blue, blue, red, {}} {
		x, y := i%3, i/3
		if got := color.NRGBAModel.Convert(img.Image.At(x, y)).(color.NRGBA); got != want {
			t.Errorf("pixel(%d,%d) = %v, want %v", x, y, got, want)
		}
	}
}

func TestDecodeRejectsMalformedXPM(t *testing.T) {
	cases := []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"unterminated string", []byte(`"1 1 1 1`)},
		{"short header", xpmStrings("1 1 1")},
		{"invalid width", xpmStrings("x 1 1 1")},
		{"invalid height", xpmStrings("1 x 1 1")},
		{"invalid color count", xpmStrings("1 1 x 1")},
		{"invalid pixel size", xpmStrings("1 1 1 x")},
		{"zero width", xpmStrings("0 1 1 1")},
		{"negative height", xpmStrings("1 -1 1 1")},
		{"negative color count", xpmStrings("1 1 -1 1")},
		{"zero pixel size", xpmStrings("1 1 1 0")},
		{"missing color", xpmStrings("1 1 1 1")},
		{"missing row", xpmStrings("1 1 1 1", "a c #123456")},
		{"short color key", xpmStrings("1 1 1 2", "a", "aa")},
		{"short pixel row", xpmStrings("2 1 1 2", "aa c #123456", "aaa")},
		{"excessive color table", xpmStrings("1 1 268435457 2")},
		{"excessive row size", xpmStrings("2 1 1 268435457")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			img, err := (Decoder{}).Decode(tc.data)
			if err == nil || img != nil {
				t.Fatalf("Decode = (%v, %v), want nil image and error", img, err)
			}
		})
	}
}
