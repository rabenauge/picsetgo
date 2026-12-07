package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestCLIBLPMipSelection(t *testing.T) {
	// BLP2 stores the mip offsets and lengths in two 16-entry tables.
	// This BGRA texture has an opaque red base and a translucent blue mip.
	const headerSize = 148 + 256*4
	data := make([]byte, headerSize+16+4)
	copy(data, "BLP2")
	for offset, value := range map[int]uint32{
		4: 1, 12: 2, 16: 2,
		20: headerSize, 24: headerSize + 16,
		84: 16, 88: 4,
	} {
		binary.LittleEndian.PutUint32(data[offset:], value)
	}
	data[8], data[9], data[11] = 3, 8, 1
	for i := headerSize; i < headerSize+16; i += 4 {
		data[i+2], data[i+3] = 255, 255
	}
	data[headerSize+16], data[headerSize+19] = 255, 128
	dir := t.TempDir()
	input := filepath.Join(dir, "texture.bin")
	if err := os.WriteFile(input, data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		args []string
		size int
		want color.NRGBA
	}{
		{"base", nil, 2, color.NRGBA{R: 255, A: 255}},
		{"mip", []string{"-mip-level", "1"}, 1, color.NRGBA{B: 255, A: 128}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output := filepath.Join(dir, tc.name+".png")
			stdout, stderr, code := runCLI(t, append(tc.args, "-o", output, input)...)
			if code != 0 {
				t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
			}
			encoded, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(encoded))
			if err != nil {
				t.Fatal(err)
			}
			if got := color.NRGBAModel.Convert(img.At(0, 0)); got != tc.want || img.Bounds() != image.Rect(0, 0, tc.size, tc.size) {
				t.Errorf("bounds=%v pixel=%v", img.Bounds(), got)
			}
		})
	}
	if _, stderr, code := runCLI(t, "-mip-level", "2", "-info", input); code != 1 || stderr == "" {
		t.Fatalf("missing mip: exit=%d stderr=%s", code, stderr)
	}
}
