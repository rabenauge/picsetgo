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

func TestCLIAVIFToPNG(t *testing.T) {
	const format = "avif"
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

func TestCLIAVIFExport(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		input := ppmInput(t)
		output := filepath.Join(t.TempDir(), "converted.avif")
		args := []string{"-o", output}
		if explicit {
			output = filepath.Join(t.TempDir(), "converted.png")
			args = []string{"-format", "avif", "-o", output}
		}
		stdout, stderr, code := runCLI(t, append(args, input)...)
		if code != 0 || stderr != "" {
			t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
		}
		stdout, stderr, code = runCLI(t, "-info", output)
		if code != 0 || stderr != "" || !strings.Contains(stdout, "format=avif width=2 height=1") {
			t.Fatalf("info exit=%d stdout=%s stderr=%s", code, stdout, stderr)
		}
	}
}
