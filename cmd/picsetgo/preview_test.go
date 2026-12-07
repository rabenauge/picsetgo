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

	"github.com/rabenauge/picsetgo"
)

func TestCLISixelPreview(t *testing.T) {
	input := filepath.Join(t.TempDir(), "input.png")
	f, err := os.Create(input)
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, image.NewGray(image.Rect(0, 0, 640, 360)))
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("fixture: %v %v", err, closeErr)
	}
	var stdout, stderr bytes.Buffer
	if code := run("picsetgo", []string{"-preview", input}, &stdout, &stderr); code != 0 {
		t.Fatalf("preview failed: %d %s", code, &stderr)
	}
	data := bytes.TrimRight(stdout.Bytes(), "\n")
	if !bytes.HasPrefix(data, []byte("\x1bP")) || !bytes.HasSuffix(data, []byte("\x1b\\")) {
		t.Fatal("stdout did not contain a complete Sixel stream")
	}
	got, err := picsetgo.Decode(data)
	if err != nil || got.Bounds().Size() != image.Pt(320, 180) {
		t.Fatalf("preview bounds: %v %v", got, err)
	}
	if output, err := os.ReadFile(input); err != nil || !bytes.HasPrefix(output, []byte("\x89PNG")) {
		t.Fatalf("preview overwrote the input: %v", err)
	}
}

func TestCLIPreviewOfConvertedGIF(t *testing.T) {
	input := ppmInput(t)
	output := filepath.Join(t.TempDir(), "out.gif")
	var stdout, stderr bytes.Buffer
	if code := run("picsetgo", []string{"-preview", "-o", output, input}, &stdout, &stderr); code != 0 {
		t.Fatalf("preview failed: %d %s", code, &stderr)
	}
	out, err := picsetgo.DecodeFile(output)
	if err != nil {
		t.Fatal(err)
	}
	got, err := picsetgo.Decode(bytes.TrimRight(stdout.Bytes(), "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds() != out.Bounds() || !strings.Contains(stderr.String(), "wrote "+output) {
		t.Fatalf("bounds %v want %v, stderr=%s", got.Bounds(), out.Bounds(), &stderr)
	}
	for x := 0; x < 2; x++ {
		if color.NRGBAModel.Convert(got.At(x, 0)) != color.NRGBAModel.Convert(out.At(x, 0)) {
			t.Fatalf("preview pixel (%d,0) differs from export", x)
		}
	}
}
