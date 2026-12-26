package main

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCollectionCLI(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "two.gif")
	var data bytes.Buffer
	p := color.Palette{color.Black, color.White}
	a, b := image.NewPaletted(image.Rect(0, 0, 1, 1), p), image.NewPaletted(image.Rect(0, 0, 1, 1), p)
	b.Pix[0] = 1
	if err := gif.EncodeAll(&data, &gif.GIF{Image: []*image.Paletted{a, b}, Delay: []int{1, 2}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	invoke := func(ok bool, args ...string) string {
		t.Helper()
		var out, stderr bytes.Buffer
		code := run("picsetgo", append(args, input), &out, &stderr)
		if (code == 0) != ok {
			t.Fatalf("%v exit %d: %s", args, code, stderr.String())
		}
		return out.String()
	}
	if !strings.Contains(invoke(true, "-collection"), "frame") {
		t.Fatal("missing frame")
	}
	if !strings.Contains(invoke(true, "-entry", "1", "-metadata-json"), "ticks") {
		t.Fatal("missing timing")
	}
	out := filepath.Join(dir, "second.png")
	invoke(true, "-entry", "1", "-o", out)
	buf, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(buf))
	if err != nil || color.GrayModel.Convert(img.At(0, 0)) != (color.Gray{Y: 255}) {
		t.Fatal(img, err)
	}
	archive := filepath.Join(dir, "all.zip")
	invoke(true, "-export-all", "-o", archive)
	r, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if len(r.File) != 2 {
		t.Fatal(r.File)
	}
	invoke(false, "-entry", "-1", "-info")
	invoke(false, "-entry", "2", "-info")
	invoke(false, "-entry", "0", "-collection")
	invoke(false, "-entry", "0", "-mip-level", "0")
	updated := filepath.Join(dir, "edited.gif")
	invoke(true, "-entry", "1", "-set-metadata", "frameDuration=90", "-o", updated)
	if data, err := os.ReadFile(updated); err != nil {
		t.Fatal(err)
	} else if g, err := gif.DecodeAll(bytes.NewReader(data)); err != nil || g.Delay[1] != 9 || g.Delay[0] != 1 {
		t.Fatal(g, err)
	}
}

func TestBigTIFFCLI(t *testing.T) {
	const input = "../../metadata/tiff/testdata/big-be.tif"
	out, stderr, code := runCLI(t, "-entry", "1", "-metadata-json", input)
	if code != 0 || !strings.Contains(out, "BigTIFF") || !strings.Contains(out, "caption 1") {
		t.Fatal(out, stderr)
	}
	dst := filepath.Join(t.TempDir(), "second.png")
	if out, stderr, code := runCLI(t, "-entry", "1", "-metadata-policy", "preserve", "-o", dst, input); code != 0 {
		t.Fatal(out, stderr)
	}
	if out, stderr, code := runCLI(t, "-metadata-json", dst); code != 0 || !strings.Contains(out, "caption 1") {
		t.Fatal(out, stderr)
	}
}
