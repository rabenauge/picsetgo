package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestJPEGLSAndScitexConversion(t *testing.T) {
	for key, b := range map[string][]byte{"jpegls": testfixture.JPEGLS(), "sct": testfixture.ScitexCT()} {
		dir := t.TempDir()
		src, dst := filepath.Join(dir, "input.bin"), filepath.Join(dir, "output.png")
		if err := os.WriteFile(src, b, 0600); err != nil {
			t.Fatal(err)
		}
		if out, stderr, code := runCLI(t, "-metadata-json", src); code != 0 || !strings.Contains(out, key) {
			t.Fatal(out, stderr)
		}
		if out, stderr, code := runCLI(t, "-o", dst, src); code != 0 {
			t.Fatal(out, stderr)
		}
	}
}
