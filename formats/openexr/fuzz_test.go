package openexr_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/rabenauge/picsetgo/formats/openexr"
)

func FuzzDecode(f *testing.F) {
	data, _ := rawEXR([]rawChannel{{"Y", 2, []uint32{0, 0x3f800000}}}, 0, 0)
	f.Add(data)
	files, err := filepath.Glob("../../testimgs/openexr/*.exr")
	if err != nil {
		f.Fatal(err)
	}
	for _, name := range files {
		b, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
	}
	tiled, _ := tiledEXR()
	f.Add(tiled)
	f.Add([]byte{0x76, 0x2f, 0x31, 1})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 65536 {
			return
		}
		cfg, err := openexr.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width > 128 || cfg.Height > 128 {
			return
		}
		original := bytes.Clone(data)
		img, err := (openexr.Decoder{}).Decode(data)
		if !bytes.Equal(original, data) {
			t.Fatal("input mutated")
		}
		if err != nil {
			if img != nil {
				t.Fatal("image returned on failure")
			}
			return
		}
		if img.Bounds().Dx() != cfg.Width || img.Bounds().Dy() != cfg.Height {
			t.Fatal("config/pixel dimensions differ")
		}
		_ = img.At(0, 0)
	})
}
