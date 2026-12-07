package main

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestTEX0CompanionPalette(t *testing.T) {
	// Both BRRES sections are big-endian. Pixel zero selects red from a
	// two-entry RGB565 palette and pixel one selects green.
	tex, pal := make([]byte, 96), make([]byte, 68)
	for _, section := range [][]byte{tex, pal} {
		binary.BigEndian.PutUint32(section[4:], uint32(len(section)))
		binary.BigEndian.PutUint32(section[8:], 1)
		binary.BigEndian.PutUint32(section[16:], 64)
	}
	copy(tex, "TEX0")
	binary.BigEndian.PutUint32(tex[24:], 1)
	binary.BigEndian.PutUint16(tex[28:], 2)
	binary.BigEndian.PutUint16(tex[30:], 1)
	binary.BigEndian.PutUint32(tex[32:], 8)
	binary.BigEndian.PutUint32(tex[36:], 1)
	tex[64] = 0x01
	copy(pal, "PLT0")
	binary.BigEndian.PutUint32(pal[24:], 1)
	binary.BigEndian.PutUint16(pal[28:], 2)
	copy(pal[64:], []byte{0xf8, 0, 0x07, 0xe0})
	dir := t.TempDir()
	texture, palette, output := filepath.Join(dir, "texture.bin"), filepath.Join(dir, "palette.bin"), filepath.Join(dir, "out.png")
	for path, data := range map[string][]byte{texture: tex, palette: pal} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	_, stderr, code := runCLI(t, "-palette", palette, "-o", output, texture)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 255}} {
		if got := color.NRGBAModel.Convert(img.At(i, 0)); got != want {
			t.Errorf("pixel %d = %v, want %v", i, got, want)
		}
	}
}
