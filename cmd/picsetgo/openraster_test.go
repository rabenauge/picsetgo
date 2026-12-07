package main

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestCLIOpenRasterRoundTrip(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "drawing.png")
	document := filepath.Join(dir, "drawing.ora")
	output := filepath.Join(dir, "preview.png")
	src := image.NewNRGBA64(image.Rect(0, 0, 2, 1))
	pixel := color.NRGBA64{R: 0x1234, G: 0x5678, B: 0x9abc, A: 0xdef0}
	src.SetNRGBA64(1, 0, pixel)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, src); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, encoded.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if stdout, stderr, code := runCLI(t, "-o", document, input); code != 0 {
		t.Fatalf("PNG to ORA exit=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	z, err := zip.OpenReader(document)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 5 || z.File[0].Name != "mimetype" || z.File[0].Method != zip.Store {
		t.Fatalf("unexpected OpenRaster ZIP entries %v", z.File)
	}
	if stdout, stderr, code := runCLI(t, "-o", output, document); code != 0 {
		t.Fatalf("ORA to PNG exit=%d stdout=%s stderr=%s", code, stdout, stderr)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	got, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got.At(1, 0) != pixel {
		t.Fatalf("round-trip pixel = %v, want %v", got.At(1, 0), pixel)
	}
}
