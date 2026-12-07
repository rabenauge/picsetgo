package sixel

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestDecodeCommands(t *testing.T) {
	red := color.NRGBA{255, 0, 0, 255}
	green := color.NRGBA{0, 255, 0, 255}
	cases := []struct {
		name, body    string
		width, height int
		pixels        map[image.Point]color.NRGBA
	}{
		{"repeat", "#1;2;100;0;0!3@", 3, 6, map[image.Point]color.NRGBA{{0, 0}: red, {1, 0}: red, {2, 0}: red}},
		{"all six bits", "#1;2;100;0;0~", 1, 6, map[image.Point]color.NRGBA{{0, 0}: red, {0, 1}: red, {0, 2}: red, {0, 3}: red, {0, 4}: red, {0, 5}: red}},
		{"carriage return overlays", "#1;2;100;0;0@@$#2;2;0;100;0A", 2, 6, map[image.Point]color.NRGBA{{0, 0}: red, {1, 0}: red, {0, 1}: green}},
		{"repeat overlays part of earlier repeat", "#1;2;100;0;0!4@$!1?#2;2;0;100;0!2@", 4, 6, map[image.Point]color.NRGBA{{0, 0}: red, {1, 0}: green, {2, 0}: green, {3, 0}: red}},
		{"next band resets column", "#1;2;100;0;0@@-@", 2, 12, map[image.Point]color.NRGBA{{0, 0}: red, {1, 0}: red, {0, 6}: red}},
		{"palette reselection", "#1;2;100;0;0@#2;2;0;100;0@#1@", 3, 6, map[image.Point]color.NRGBA{{0, 0}: red, {1, 0}: green, {2, 0}: red}},
		{"palette redefinition preserves pixels", "#1;2;100;0;0@#1;2;0;100;0@", 2, 6, map[image.Point]color.NRGBA{{0, 0}: red, {1, 0}: green}},
		{"percent rounding", "#1;2;50;25;75@", 1, 6, map[image.Point]color.NRGBA{{0, 0}: {128, 64, 191, 255}}},
		{"blank columns", "#1;2;100;0;0!2?@", 3, 6, map[image.Point]color.NRGBA{{2, 0}: red}},
		{"line breaks", "#1;2;100;0;0@\r\n@", 2, 6, map[image.Point]color.NRGBA{{0, 0}: red, {1, 0}: red}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, wrapped := range []bool{false, true} {
				data := tc.body
				if wrapped {
					data = "\x1bPq" + data + "\x1b\\"
				}
				img, err := (Decoder{}).Decode([]byte(data))
				if err != nil {
					t.Fatal(err)
				}
				if img.Bounds() != image.Rect(0, 0, tc.width, tc.height) {
					t.Fatalf("bounds = %v", img.Bounds())
				}
				for y := 0; y < tc.height; y++ {
					for x := 0; x < tc.width; x++ {
						want := tc.pixels[image.Pt(x, y)]
						if got := color.NRGBAModel.Convert(img.Image.At(x, y)).(color.NRGBA); got != want {
							t.Errorf("wrapped=%v pixel(%d,%d) = %v, want %v", wrapped, x, y, got, want)
						}
					}
				}
			}
		})
	}
}

func TestDecodeRejectsMalformedCommands(t *testing.T) {
	cases := []struct{ name, body, message string }{
		{"empty image", "", "empty Sixel image"},
		{"missing repeat count", "!@", "invalid Sixel repeat"},
		{"missing repeated pixel", "!3", "truncated Sixel repeat"},
		{"invalid repeated pixel", "!3 ", "invalid Sixel pixel code"},
		{"repeat count overflow", "!999999999999999999999999@", "invalid Sixel repeat"},
		{"repeat pixel limit", "!16666667@", "pixel limit"},
		{"missing color index", "#;2;100;0;0@", "invalid Sixel color index"},
		{"unsupported color mode", "#1;1;100;0;0@", "unsupported color spec type"},
		{"missing color component", "#1;2;100;0;", "truncated color spec"},
		{"invalid color separator", "#1;2;100@", "invalid color spec separator"},
		{"invalid color component", "#1;2;x;0;0@", "expected decimal number"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			img, err := (Decoder{}).Decode([]byte("\x1bPq" + tc.body + "\x1b\\"))
			if err == nil || img != nil {
				t.Fatalf("Decode = (%v, %v), want nil image and error", img, err)
			}
			if !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("error = %q, want %q", err, tc.message)
			}
		})
	}
}
