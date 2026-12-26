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

func TestGXT(t *testing.T) {
	dir := t.TempDir()
	input, dst := filepath.Join(dir, "vita.bin"), filepath.Join(dir, "vita.png")
	if err := os.WriteFile(input, testfixture.GXT(), 0600); err != nil {
		t.Fatal(err)
	}
	if out, stderr, code := runCLI(t, "-entry", "2", "-metadata-json", input); code != 0 || !strings.Contains(out, "PlayStation Vita") || !strings.Contains(out, "\"paletteEntries\":256") {
		t.Fatal(out, stderr)
	}
	if out, stderr, code := runCLI(t, "-texture-index", "1", "-mip-level", "1", "-o", dst, input); code != 0 {
		t.Fatal(out, stderr)
	}
	b, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil || img.At(0, 0) != (color.NRGBA{11, 22, 33, 44}) {
		t.Fatal(img, err)
	}
}
