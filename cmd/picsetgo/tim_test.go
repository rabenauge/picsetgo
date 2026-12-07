package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestCLIPNGToTIM(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "source.png")
	output := filepath.Join(dir, "texture.tim")
	src := image.NewNRGBA(image.Rect(0, 0, 4, 1))
	src.SetNRGBA(1, 0, color.NRGBA{G: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := runCLI(t, "-tim-bpp", "4", "-o", output, input); code != 0 {
		t.Fatalf("exit=%d: %s", code, stderr)
	}
	got, err := picsetgo.DecodeFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if got.Format != "tim" || got.Meta["bitDepth"] != 4 || got.At(1, 0) != src.At(1, 0) {
		t.Fatalf("decoded %s, metadata %v, pixel %v", got.Format, got.Meta, got.At(1, 0))
	}
}

func TestCLIRejectsInvalidTIMFlags(t *testing.T) {
	for _, tc := range []struct{ depth, ext string }{{"12", ".tim"}, {"16", ".png"}} {
		output := filepath.Join(t.TempDir(), "texture"+tc.ext)
		if _, stderr, code := runCLI(t, "-tim-bpp", tc.depth, "-o", output, ppmInput(t)); code != 2 || stderr == "" {
			t.Fatalf("depth %s output %s: exit=%d stderr=%q", tc.depth, tc.ext, code, stderr)
		}
		if _, err := os.Stat(output); !os.IsNotExist(err) {
			t.Fatalf("unexpected output %s: %v", output, err)
		}
	}
}
