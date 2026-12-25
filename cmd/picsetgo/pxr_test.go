package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestPXRCopyDescription(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "input.bin"), filepath.Join(dir, "output.png")
	if err := os.WriteFile(src, testfixture.PXR(), 0600); err != nil {
		t.Fatal(err)
	}
	if out, stderr, code := runCLI(t, "-metadata-policy", "preserve", "-o", dst, src); code != 0 {
		t.Fatal(out, stderr)
	}
	if out, stderr, code := runCLI(t, "-metadata-json", dst); code != 0 || !strings.Contains(out, "Studio test") {
		t.Fatal(out, stderr)
	}
}
