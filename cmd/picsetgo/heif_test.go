//go:build libheif && cgo

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIHEICAndAVIFToPNG(t *testing.T) {
	for _, format := range []string{"heic", "avif"} {
		t.Run(format, func(t *testing.T) {
			input := filepath.Join("..", "..", "internal", "heif", "testdata", "alpha."+format)
			output := filepath.Join(t.TempDir(), "converted.png")
			stdout, stderr, code := runCLI(t, "-o", output, input)
			if code != 0 || stderr != "" {
				t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds() != image.Rect(0, 0, 3, 2) {
				t.Fatalf("bounds=%v", img.Bounds())
			}
			if got := color.NRGBAModel.Convert(img.At(1, 1)); got != (color.NRGBA{R: 80, G: 120, B: 160, A: 128}) {
				t.Fatalf("pixel=%v", got)
			}
			stdout, stderr, code = runCLI(t, "-info", input)
			if code != 0 || stderr != "" || !strings.Contains(stdout, "format="+format+" width=3 height=2") {
				t.Fatalf("info exit=%d stdout=%s stderr=%s", code, stdout, stderr)
			}
		})
	}
}
