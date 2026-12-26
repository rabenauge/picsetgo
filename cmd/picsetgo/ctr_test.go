package main

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestCTRImport(t *testing.T) {
	dir := t.TempDir()
	for key, b := range map[string][]byte{"bclim": testfixture.BCLIM(), "ctpk": testfixture.CTPK()} {
		path := filepath.Join(dir, key+".bin")
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
		if out, stderr, code := runCLI(t, "-metadata-json", path); code != 0 || !strings.Contains(out, "Nintendo 3DS") {
			t.Fatal(out, stderr)
		}
		if key == "bclim" {
			continue
		}
		if out, stderr, code := runCLI(t, "-entry", "2", "-metadata-json", path); code != 0 || !strings.Contains(out, "mask.tga") {
			t.Fatal(out, stderr)
		}
		dst := filepath.Join(dir, "mip.png")
		if out, stderr, code := runCLI(t, "-texture-index", "1", "-mip-level", "1", "-o", dst, path); code != 0 {
			t.Fatal(out, stderr)
		}
		raw, err := os.ReadFile(dst)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(raw))
		if err != nil || cfg.Width != 8 || cfg.Height != 4 {
			t.Fatal(cfg, err)
		}
	}
}
