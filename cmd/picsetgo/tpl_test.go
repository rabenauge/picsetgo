package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/tpl"
)

func TestCLITPLRoundTrip(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.png")
	texture := filepath.Join(dir, "texture.tpl")
	output := filepath.Join(dir, "output.png")
	src := image.NewNRGBA(image.Rect(0, 0, 5, 3))
	pixel := color.NRGBA{R: 12, G: 23, B: 34, A: 45}
	src.SetNRGBA(4, 2, pixel)
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if stdout, stderr, code := runCLI(t, "-o", texture, source); code != 0 {
		t.Fatalf("PNG to TPL exit=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	if stdout, stderr, code := runCLI(t, "-o", output, texture); code != 0 {
		t.Fatalf("TPL to PNG exit=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != src.Bounds() || img.At(4, 2) != pixel {
		t.Fatalf("round trip image %v with pixel %v", img.Bounds(), img.At(4, 2))
	}
}

func TestCLISelectsTPLTextureAndMip(t *testing.T) {
	base := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	mip := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	mip.SetNRGBA(1, 1, color.NRGBA{G: 255, A: 255})
	var buf bytes.Buffer
	err := tpl.EncodeTextures(&buf, []tpl.Texture{
		{Format: tpl.RGBA8, Levels: []image.Image{base}},
		{Format: tpl.C4, PaletteFormat: tpl.PaletteRGB5A3, Levels: []image.Image{base, mip}},
	})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "source.bin") // Select by signature.
	output := filepath.Join(dir, "level.png")
	if err := os.WriteFile(input, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	text, diagnostic, status := runCLI(t, "-texture-index", "1", "-mip-level", "1", "-import-report-json", input)
	var report picsetgo.ImportReport
	if status != 0 || json.Unmarshal([]byte(text), &report) != nil || report.Source.EntryIndex == nil || *report.Source.EntryIndex != 2 || report.Source.Width != 2 || len(report.Findings) != 0 {
		t.Fatal(text, diagnostic)
	}
	if stdout, stderr, code := runCLI(t, "-texture-index", "1", "-mip-level", "1", "-o", output, input); code != 0 {
		t.Fatalf("selected TPL mip exit=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	f, err := os.Open(output)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	pixels, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if pixels.Bounds() != mip.Bounds() || pixels.At(1, 1) != mip.At(1, 1) {
		t.Fatalf("selected mip bounds or pixel: %v, %v", pixels.Bounds(), pixels.At(1, 1))
	}
}
