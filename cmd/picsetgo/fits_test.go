package main

import (
	"bytes"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestCLIFITS(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "sky.fts"), filepath.Join(dir, "out.png")
	if err := os.WriteFile(input, testfixture.FITS(), 0600); err != nil {
		t.Fatal(err)
	}
	if out, stderr, code := runCLI(t, "-entry", "1", "-metadata-json", input); code != 0 || !strings.Contains(out, "RGB") || !strings.Contains(out, "Example 1") || strings.Contains(out, "M 31") {
		t.Fatal(out, stderr)
	}
	if out, stderr, code := runCLI(t, "-entry", "0", "-metadata-policy", "preserve", "-o", output, input); code != 0 {
		t.Fatal(out, stderr)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.At(0, 0) != (color.Gray16{Y: 32768}) {
		t.Fatal(img.At(0, 0))
	}
	if out, stderr, code := runCLI(t, "-metadata-json", output); code != 0 || !strings.Contains(out, "M 31") {
		t.Fatal(out, stderr)
	}
}
