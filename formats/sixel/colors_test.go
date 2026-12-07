package sixel

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestDecodeRejectsOutOfRangeRGBPercentages(t *testing.T) {
	// RGB components are percentages, not arbitrary integers. The large
	// values also exercise overflow before conversion to eight-bit colors.
	for channel := 0; channel < 3; channel++ {
		for _, value := range []string{"101", "2147483647", "9223372036854775807"} {
			t.Run(fmt.Sprintf("channel%d/%s", channel, value), func(t *testing.T) {
				components := []string{"25", "50", "75"}
				components[channel] = value
				data := []byte("#1;2;" + strings.Join(components, ";") + "@")
				original := bytes.Clone(data)
				img, err := (Decoder{}).Decode(data)
				if err == nil || img != nil {
					t.Fatalf("Decode=(%v,%v), want nil image and error", img, err)
				}
				if !bytes.Equal(data, original) {
					t.Fatal("failed decode changed input")
				}
			})
		}
	}
}

func TestRGBPercentageBoundariesThroughPNG(t *testing.T) {
	for _, tc := range []struct {
		components string
		want       color.NRGBA
	}{
		{"0;1;100", color.NRGBA{0, 3, 255, 255}},
		{"99;50;2", color.NRGBA{252, 128, 5, 255}},
	} {
		t.Run(tc.components, func(t *testing.T) {
			data := []byte("\x1bPq#1;2;" + tc.components + "@\x1b\\")
			original := bytes.Clone(data)
			decoded, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := picsetgo.EncodePNG(decoded)
			if err != nil {
				t.Fatal(err)
			}
			exported, err := png.Decode(bytes.NewReader(encoded))
			if err != nil {
				t.Fatal(err)
			}
			for _, img := range []image.Image{decoded.Image, exported} {
				if img.Bounds() != image.Rect(0, 0, 1, 6) {
					t.Fatalf("bounds=%v", img.Bounds())
				}
				for y := 0; y < 6; y++ {
					want := color.NRGBA{}
					if y == 0 {
						want = tc.want
					}
					if got := color.NRGBAModel.Convert(img.At(0, y)); got != want {
						t.Fatalf("pixel(0,%d)=%v, want %v", y, got, want)
					}
				}
			}
			if !bytes.Equal(data, original) {
				t.Fatal("input changed")
			}
		})
	}
}
