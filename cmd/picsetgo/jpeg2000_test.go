package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestCLIPNGToJPEG2000(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "source.png")
	src := image.NewNRGBA64(image.Rect(0, 0, 3, 2))
	src.SetNRGBA64(1, 0, color.NRGBA64{R: 0x1234, G: 0x5678, B: 0x9abc, A: 0xdef0})
	src.SetNRGBA64(2, 1, color.NRGBA64{R: 0xabcd, G: 0x2345, B: 0x6789})
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ format, signature string }{
		{"jp2", "\x00\x00\x00\x0cjP  \r\n\x87\n"},
		{"j2k", "\xff\x4f\xff\x51"},
	} {
		t.Run(tc.format, func(t *testing.T) {
			output := filepath.Join(dir, "output."+tc.format)
			if stdout, stderr, code := runCLI(t, "-o", output, input); code != 0 {
				t.Fatalf("exit=%d stdout=%s stderr=%s", code, stdout, stderr)
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.HasPrefix(data, []byte(tc.signature)) {
				t.Fatalf("missing %s signature", tc.format)
			}
			img, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if got, ok := img.Image.(*image.NRGBA64); !ok || got.Bounds() != src.Bounds() || !bytes.Equal(got.Pix, src.Pix) {
				t.Fatalf("%s export altered image samples", tc.format)
			}
		})
	}
}
