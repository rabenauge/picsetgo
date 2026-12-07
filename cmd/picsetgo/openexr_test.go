package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIOpenEXRImport(t *testing.T) {
	input := filepath.Join("..", "..", "testimgs", "openexr", "grad_half_zip.exr")
	output := filepath.Join(t.TempDir(), "preview.png")
	stdout, stderr, code := runCLI(t, "-o", output, input)
	if code != 0 || !strings.Contains(stdout, "format=openexr width=71 height=40") || !strings.Contains(stderr, "preview") {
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
	if img.Bounds() != image.Rect(0, 0, 71, 40) {
		t.Fatal(img.Bounds())
	}
	stdout, stderr, code = runCLI(t, "-info-json", input)
	var info struct {
		Format        string
		Width, Height int
		Meta          map[string]any
		Warnings      []string
	}
	if code != 0 || json.Unmarshal([]byte(stdout), &info) != nil || info.Format != "openexr" || info.Width != 71 || info.Height != 40 || info.Meta["compression"] != "zip" || len(info.Warnings) == 0 {
		t.Fatalf("info=%s stderr=%s", stdout, stderr)
	}
}
