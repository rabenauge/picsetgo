package sixel

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strconv"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func FuzzDecodeSixel(f *testing.F) {
	for _, seed := range []string{
		"", "not sixel", "#0@", "\x1bPq~\x1b\\", "#0?",
		"#1;2;100;0;0!3~$#2;2;0;100;0A-#1@",
		"\x1bPq\"1;1;4;12#1;2;50;25;75!2?A-#1~\x1b\\",
		"\x1bP0;1;0q\"1;1;40;5#0;2;20;0;100!40A\x1b\\\n",
		"#1;2;100;0;0@#1;2;0;0;100@#1@",
		"#0@" + strings.Repeat("-", 30) + "!2~",
		"#0!2700~", // A small input with substantial repeat expansion.
		"#0!0@~", "#0!", "#0!@", "#0!3", "#0!3 ",
		"#", "#;2;0;0;0@", "#1;", "#1;2;100;0;",
		"#1;2;101;0;0@", "#1;1;100;0;0@",
		"#9223372036854775808@", "#1;2;9223372036854775808;0;0@",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if !withinSixelFuzzBudget(data) {
			t.Skip()
		}
		original := bytes.Clone(data)
		matched := (Decoder{}).Match(data)
		decoded, err := (Decoder{}).Decode(data)
		if !bytes.Equal(data, original) {
			t.Fatal("decoder mutated input")
		}
		if err != nil {
			if decoded != nil {
				t.Fatal("failed decode returned an image")
			}
			return
		}
		if !matched || decoded == nil || decoded.Image == nil || decoded.Bounds().Empty() {
			t.Fatal("invalid successful decode")
		}
		bounds := decoded.Bounds()
		if bounds.Min != (image.Point{}) || bounds.Dx() > 16384/bounds.Dy() {
			t.Fatalf("decode exceeded fuzz pixel budget: %v", bounds)
		}
		if decoded.Format != "sixel" || len(decoded.Frames) != 0 || len(decoded.Warnings) != 0 {
			t.Fatalf("format=%q frames=%d warnings=%v", decoded.Format, len(decoded.Frames), decoded.Warnings)
		}
		if decoded.Meta["width"] != bounds.Dx() || decoded.Meta["height"] != bounds.Dy() {
			t.Fatalf("metadata=%v bounds=%v", decoded.Meta, bounds)
		}
		encoded, err := picsetgo.EncodePNG(decoded)
		if err != nil {
			t.Fatal(err)
		}
		exported, err := png.Decode(bytes.NewReader(encoded))
		if err != nil {
			t.Fatal(err)
		}
		if exported.Bounds() != bounds {
			t.Fatal("PNG changed image bounds")
		}
		for y := 0; y < bounds.Dy(); y++ {
			for x := 0; x < bounds.Dx(); x++ {
				want := color.NRGBAModel.Convert(decoded.Image.At(x, y)).(color.NRGBA)
				if want.A != 0 && want.A != 255 {
					t.Fatalf("pixel(%d,%d) has partial alpha %d", x, y, want.A)
				}
				if got := color.NRGBAModel.Convert(exported.At(x, y)); got != want {
					t.Fatalf("PNG pixel(%d,%d)=%v, want %v", x, y, got, want)
				}
			}
		}
	})
}

// Conservatively overestimate expansion without using the production parser.
// Every printable sixel byte counts as a column, even in ignored attributes;
// every repeat also contributes its count, and every '-' contributes a band.
// This bounds both the run slice (including overlays) and the final canvas
// BEFORE Decode. Input length alone cannot bound compressed Sixel allocation.
func withinSixelFuzzBudget(data []byte) bool {
	if len(data) > 4096 {
		return false
	}
	columns, bands := 0, 1
	var width, height int
	for i, b := range data {
		if b >= '?' && b <= '~' {
			columns++
		}
		if b == '-' {
			bands++
		}
		if b == '"' {
			end := i + 1
			for end < len(data) && (data[end] == ';' || data[end] >= '0' && data[end] <= '9') {
				end++
			}
			fields := strings.Split(string(data[i+1:end]), ";")
			for field, dim := range []*int{&width, &height} {
				if field+2 < len(fields) && fields[field+2] != "" {
					value, err := strconv.Atoi(fields[field+2])
					if err != nil || value > 16384 {
						return false
					}
					*dim = max(*dim, value)
				}
			}
		}
		if b == '!' {
			count := 0
			for j := i + 1; j < len(data) && data[j] >= '0' && data[j] <= '9'; j++ {
				count = count*10 + int(data[j]-'0')
				if count > 4096 {
					return false
				}
			}
			columns += count
		}
		if columns > 4096 || columns > 16384/(bands*6) {
			return false
		}
	}
	return max(columns, width) <= 16384/max(bands*6, height)
}

func TestSixelFuzzBudget(t *testing.T) {
	for _, tc := range []struct {
		name, data string
		want       bool
	}{
		{"small repeat", "#0!2700~", true},
		{"many bands", "#0@" + strings.Repeat("-", 1000), true},
		{"wide canvas", "#0!3000~", false},
		{"tall canvas", "#0!100~" + strings.Repeat("-", 30), false},
		{"overlaid repeats", "#0" + strings.Repeat("!100@$", 50), false},
		{"integer overflow", "#0!999999999999999999999999@", false},
		{"oversized input", "#0" + strings.Repeat("?", 4096), false},
		{"oversized declared raster", "\x1bPq\"1;1;700;100#0@\x1b\\", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := withinSixelFuzzBudget([]byte(tc.data)); got != tc.want {
				t.Fatalf("within budget=%v, want %v", got, tc.want)
			}
		})
	}
}
