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

func TestCLIDDSExport(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "in.png"), filepath.Join(dir, "out.dds")
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 33, 16))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if out, stderr, code := runCLI(t, "-dds-compression", "bc7", "-dds-linear", "-dds-mipmaps", "2", "-o", output, input); code != 0 {
		t.Fatal(out, stderr)
	}
	c, err := picsetgo.OpenCollection(output)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	m, err := c.Metadata(2)
	if err != nil || m.Texture == nil || m.Texture.GPUCompression != "BC7" || m.Texture.SRGB || m.Texture.BlockWidth != 4 || m.Texture.MipmapCount != 3 || m.Entry.Width != 8 {
		t.Fatal(m, err)
	}
	for _, args := range [][]string{{"-dds-compression", "invalid", "-o", output, input}, {"-dds-compression", "bc1", "-o", output + ".png", input}} {
		if _, _, code := runCLI(t, args...); code == 0 {
			t.Fatal("accepted", args)
		}
	}
}
