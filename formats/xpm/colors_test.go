package xpm

import (
	"bytes"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestDecodeInvalidHexUsesBlackFallback(t *testing.T) {
	// Malformed colors must use the existing opaque-black fallback as a
	// whole, rather than retaining whichever channels happened to parse.
	for _, spec := range []string{"#Gfa", "#fGa", "#faG", "#-fa", "#f-a", "#fa-", "#GG1122", "#11GG22", "#1122GG"} {
		t.Run(spec, func(t *testing.T) {
			img, err := (Decoder{}).Decode(xpmStrings("1 1 1 1", "a c "+spec, "a"))
			if err != nil {
				t.Fatal(err)
			}
			want := color.NRGBA{A: 255}
			if got := color.NRGBAModel.Convert(img.Image.At(0, 0)); got != want {
				t.Fatalf("malformed color %q = %v, want fallback %v", spec, got, want)
			}
		})
	}
}

func TestDecodeColorSelectionThroughPNG(t *testing.T) {
	for _, tc := range []struct {
		name string
		line string
		want color.NRGBA
	}{
		{"mixed-case hex", "  c #aB01fE", color.NRGBA{171, 1, 254, 255}},
		{"transparent space", "  c nOnE", color.NRGBA{}},
		{"color before monochrome", "  c #123456 m #ffffff", color.NRGBA{18, 52, 86, 255}},
		{"color after grayscale", "  g #ffffff c #123456", color.NRGBA{18, 52, 86, 255}},
		{"multiword color with following fields", "  s background c Light Blue m #ffffff", color.NRGBA{173, 216, 230, 255}},
		{"symbolic value equal to a key", "  s c c Light Blue", color.NRGBA{173, 216, 230, 255}},
		{"case and whitespace in color names", "  c DARK\t slate   GrEy", color.NRGBA{47, 79, 79, 255}},
		{"numbered color name", "  c grey50", color.NRGBA{127, 127, 127, 255}},
		{"X11 green", "  c green", color.NRGBA{0, 255, 0, 255}},
		{"multiword fallback without color key", "  m black g Light Blue", color.NRGBA{173, 216, 230, 255}},
		{"monochrome fallback", "  m #123456", color.NRGBA{18, 52, 86, 255}},
		{"unknown name fallback", "  c unknown-color", color.NRGBA{A: 255}},
		{"missing spec fallback", " ", color.NRGBA{A: 255}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Leading/trailing spaces are pixel codes, not row whitespace.
			data := xpmStrings("3 1 2 1", tc.line, ". c #fedcba", " . ")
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
			for x, want := range []color.NRGBA{tc.want, {254, 220, 186, 255}, tc.want} {
				if got := color.NRGBAModel.Convert(decoded.Image.At(x, 0)); got != want {
					t.Errorf("decoded pixel %d = %v, want %v", x, got, want)
				}
				if got := color.NRGBAModel.Convert(exported.At(x, 0)); got != want {
					t.Errorf("PNG pixel %d = %v, want %v", x, got, want)
				}
			}
			if !bytes.Equal(data, original) {
				t.Fatal("input changed")
			}
		})
	}
}

func TestMatchQuotedHeader(t *testing.T) {
	for _, tc := range []struct {
		data string
		want bool
	}{
		{`"1 1 1 1"`, true},
		{" \n\t/* XPM */", true},
		{`"x 1 1 1"`, false},
		{`"1 x 1 1"`, false},
		{`"1 1 x 1"`, false},
		{`"1 1 1 x"`, false},
		{`"1 1 1"`, false},
		{`"1 1 1 1\`, false},
		{`"1 1 1 1\"`, false},
		{"", false},
	} {
		if got := (Decoder{}).Match([]byte(tc.data)); got != tc.want {
			t.Errorf("Match(%q) = %v, want %v", tc.data, got, tc.want)
		}
	}
}
