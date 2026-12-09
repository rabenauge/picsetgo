package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestCLIIconFormatConversions(t *testing.T) {
	for _, tc := range []struct {
		format string
		bounds image.Rectangle
		pixel  color.NRGBA
	}{
		{"xbm", image.Rect(0, 0, 3, 2), color.NRGBA{A: 255}},
		{"icns", image.Rect(0, 0, 1024, 1024), color.NRGBA{R: 255, A: 128}},
		{"ico", image.Rect(0, 0, 256, 256), color.NRGBA{R: 255, A: 128}},
	} {
		t.Run(tc.format, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "source.png")
			encoded := filepath.Join(dir, "image."+tc.format)
			output := filepath.Join(dir, "decoded.png")
			pixels := image.NewNRGBA(image.Rect(0, 0, 3, 2))
			for y := range 2 {
				for x := range 3 {
					pixels.SetNRGBA(x, y, tc.pixel)
				}
			}
			var source bytes.Buffer
			if err := png.Encode(&source, pixels); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(input, source.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			for _, args := range [][]string{{"-o", encoded, input}, {"-o", output, encoded}} {
				if stdout, stderr, code := runCLI(t, args...); code != 0 {
					t.Fatalf("%v: exit=%d stdout=%q stderr=%q", args, code, stdout, stderr)
				}
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Bounds() != tc.bounds {
				t.Fatalf("bounds=%v, want %v", decoded.Bounds(), tc.bounds)
			}
			center := tc.bounds.Max.Div(2)
			if got := color.NRGBAModel.Convert(decoded.At(center.X, center.Y)); got != tc.pixel {
				t.Fatalf("center=%v, want %v", got, tc.pixel)
			}
			original, err := os.ReadFile(encoded)
			if err != nil {
				t.Fatal(err)
			}
			if stdout, stderr, code := runCLI(t, "-format", tc.format, encoded); code != 2 {
				t.Fatalf("same-format conversion without -o: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			if current, err := os.ReadFile(encoded); err != nil || !bytes.Equal(original, current) {
				t.Fatalf("source changed after rejected conversion, read error=%v", err)
			}
		})
	}
}
