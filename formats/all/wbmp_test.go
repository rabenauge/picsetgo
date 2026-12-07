package all_test

import (
	"bytes"
	"image"
	"testing"
	"testing/iotest"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
)

func TestWBMPImportsThroughRegistry(t *testing.T) {
	// The 960-byte file also matches the Atari Graphics 0 screen dump length.
	screenSize := make([]byte, 960)
	copy(screenSize, []byte{0, 0, 8, 0x87, 0x3b})

	// These raster bytes also satisfy the TGA header heuristic.
	tgaHeader := make([]byte, 24)
	copy(tgaHeader, []byte{0, 0, 10, 10})
	tgaHeader[12], tgaHeader[14], tgaHeader[16] = 1, 1, 24

	for _, tc := range []struct {
		name   string
		data   []byte
		width  int
		height int
	}{
		{"small", []byte{0, 0, 1, 1, 0x80}, 1, 1},
		{"raw screen length", screenSize, 8, 955},
		{"TGA header heuristic", tgaHeader, 10, 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, decode := range []func([]byte) (*picsetgo.Image, error){
				picsetgo.Decode,
				func(data []byte) (*picsetgo.Image, error) {
					return picsetgo.DecodeReader(iotest.OneByteReader(bytes.NewReader(data)))
				},
			} {
				got, err := decode(tc.data)
				if err != nil {
					t.Fatal(err)
				}
				if want := image.Rect(0, 0, tc.width, tc.height); got.Format != "wbmp" || got.Bounds() != want {
					t.Fatalf("decoded %s %v, want wbmp %v", got.Format, got.Bounds(), want)
				}
			}
			got, err := picsetgo.DecodeBySignature(tc.data)
			if got != nil || err != nil {
				t.Fatalf("WBMP must not claim a signature match: %v, %v", got, err)
			}
		})
	}
}
