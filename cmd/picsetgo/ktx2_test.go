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

func TestCLIKTX2RoundTripAndMipSelection(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.png")
	texture := filepath.Join(dir, "texture.ktx2")
	selected := filepath.Join(dir, "texture.bin")
	out := filepath.Join(dir, "mip.png")
	src := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	want := color.NRGBA{R: 255, A: 128}
	for y := range 2 {
		for x := range 4 {
			src.SetNRGBA(x, y, want)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if stdout, stderr, code := runCLI(t, "-ktx2-mipmaps", "1", "-o", texture, source); code != 0 {
		t.Fatalf("PNG to KTX2 exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if err := os.Rename(texture, selected); err != nil {
		t.Fatal(err)
	}
	if stdout, stderr, code := runCLI(t, "-mip-level", "1", "-o", out, selected); code != 0 {
		t.Fatalf("KTX2 mip to PNG exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 2, 1) || img.At(1, 0) != want {
		t.Fatalf("mip bounds=%v, pixel=%v", img.Bounds(), img.At(1, 0))
	}
}
