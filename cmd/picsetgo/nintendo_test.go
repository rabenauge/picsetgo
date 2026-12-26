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

func TestNintendoImport(t *testing.T) {
	for key, b := range map[string][]byte{"gtx": testfixture.GTX(), "xtx": testfixture.XTX(), "txtr": testfixture.TXTR(), "bflim": testfixture.BFLIM()} {
		t.Run(key, func(t *testing.T) {
			dir := t.TempDir()
			path, dst := filepath.Join(dir, "texture.bin"), filepath.Join(dir, "out.png")
			if err := os.WriteFile(path, b, 0600); err != nil {
				t.Fatal(err)
			}
			if out, stderr, code := runCLI(t, "-metadata-json", path); code != 0 || !strings.Contains(out, key) {
				t.Fatal(out, stderr)
			}
			args := []string{"-o", dst, path}
			want := color.NRGBA{255, 0, 0, 255}
			if key != "bflim" {
				args = append([]string{"-mip-level", "1"}, args...)
			} else {
				want = color.NRGBA{17, 34, 51, 128}
			}
			if key == "gtx" {
				args = append([]string{"-texture-index", "1"}, args...)
			}
			if out, stderr, code := runCLI(t, args...); code != 0 {
				t.Fatal(out, stderr)
			}
			data, err := os.ReadFile(dst)
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(data))
			if err != nil || color.NRGBAModel.Convert(img.At(0, 0)) != want {
				t.Fatal(img, err)
			}
		})
	}
}
