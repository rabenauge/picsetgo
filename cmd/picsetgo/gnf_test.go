package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestCLITGAAndGNF(t *testing.T) {
	dir := t.TempDir()
	input, tga, gnf, out := filepath.Join(dir, "in.png"), filepath.Join(dir, "out.tga"), filepath.Join(dir, "out.gnf"), filepath.Join(dir, "mip.png")
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 17, 9))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"-tga-rle", "-o", tga, input},
		{"-gnf-linear", "-gnf-mipmaps", "2", "-o", gnf, tga},
		{"-mip-level", "2", "-o", out, gnf},
	} {
		if stdout, stderr, code := runCLI(t, args...); code != 0 {
			t.Fatal(stdout, stderr)
		}
	}
	bts, err := os.ReadFile(tga)
	if err != nil || bts[2] != 10 {
		t.Fatal("expected TGA RLE", err)
	}
	c, err := picsetgo.OpenCollection(gnf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	m, err := c.Metadata(2)
	if err != nil || c.Len() != 3 || m.Texture == nil || m.Texture.SRGB || m.Texture.NativeFlags["pitch"] != 32 || m.Texture.Platform != "PlayStation 4" {
		t.Fatal(m, err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	mip, err := png.Decode(bytes.NewReader(raw))
	if err != nil || mip.Bounds().Size() != image.Pt(4, 2) {
		t.Fatal(mip, err)
	}
}

func TestCLIGNFCompression(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "in.png"), filepath.Join(dir, "out.gnf")
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 33, 16))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if out, stderr, code := runCLI(t, "-gnf-compression", "bc3", "-gnf-mipmaps", "1", "-o", output, input); code != 0 {
		t.Fatal(out, stderr)
	}
	c, err := picsetgo.OpenCollection(output)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	m, err := c.Metadata(1)
	if err != nil || m.Texture == nil || m.Texture.GPUCompression != "BC3" || !m.Texture.SRGB || m.Texture.BlockWidth != 4 || m.Texture.MipmapCount != 2 {
		t.Fatal(m, err)
	}
	for _, args := range [][]string{{"-gnf-compression", "invalid", "-o", output, input}, {"-gnf-compression", "bc1", "-o", output + ".png", input}} {
		if _, _, code := runCLI(t, args...); code == 0 {
			t.Fatal("accepted", args)
		}
	}
}
