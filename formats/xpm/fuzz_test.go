package xpm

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

func FuzzDecode(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte(`"1 1 1 1\`))
	f.Add([]byte(`"1 1 1 1" "a c #123456" "a"`))
	f.Add(xpmStrings("3 2 3 2", ".. c None", "rr c #a3F", "bb m black c #123456", "rr..bb", "bbrr.."))
	f.Add(xpmStrings("3 1 2 1", "  c None", ". c #123456", " . "))
	f.Add(xpmStrings("1 1 1 1", "a c #fGa", "a"))
	f.Add(xpmStrings("1 1 1 1", "a c unknown-color", "z"))
	f.Add(xpmStrings("2 1 1 2", "aa c #123456", "aaa"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 65536 {
			t.Skip()
		}
		var width, height int
		// Use the parser's header extraction only to limit allocation, not
		// as a correctness oracle. Fixed tests cover production size limits.
		if quoted := extractQuotedStrings(data); len(quoted) > 0 {
			if fields := strings.Fields(quoted[0]); len(fields) >= 4 {
				width, _ = strconv.Atoi(fields[0])
				height, _ = strconv.Atoi(fields[1])
				if width > 0 && height > 0 && (width > 4096 || height > 4096/width) {
					t.Skip()
				}
			}
		}
		original := bytes.Clone(data)
		matched := (Decoder{}).Match(data)
		decoded, err := (Decoder{}).Decode(data)
		if !bytes.Equal(data, original) {
			t.Fatal("parser mutated input")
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
		if decoded.Format != "xpm" || decoded.Bounds() != image.Rect(0, 0, width, height) {
			t.Fatalf("format=%q bounds=%v, want %dx%d", decoded.Format, decoded.Bounds(), width, height)
		}
		encoded, err := picsetgo.EncodePNG(decoded)
		if err != nil {
			t.Fatal(err)
		}
		exported, err := png.Decode(bytes.NewReader(encoded))
		if err != nil {
			t.Fatal(err)
		}
		if exported.Bounds() != decoded.Bounds() {
			t.Fatal("PNG changed image bounds")
		}
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				want := color.NRGBAModel.Convert(decoded.Image.At(x, y))
				if got := color.NRGBAModel.Convert(exported.At(x, y)); got != want {
					t.Fatalf("PNG pixel(%d,%d)=%v, want %v", x, y, got, want)
				}
			}
		}
	})
}
