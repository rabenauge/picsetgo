package all_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestPNGAndWorkbenchIconDispatch(t *testing.T) {
	sample := color.NRGBA64{R: 0x4321, G: 0xabcd, B: 0xfedc, A: 0x1357}
	src := image.NewNRGBA64(image.Rect(0, 0, 1, 1))
	src.SetNRGBA64(0, 0, sample)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, src); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		format string
		data   []byte
	}{
		{"png", encoded.Bytes()},
		{"amigaicon", bytes.Repeat(encoded.Bytes(), 2)},
	} {
		t.Run(tc.format, func(t *testing.T) {
			img, err := picsetgo.DecodeReader(bytes.NewReader(tc.data))
			if err != nil {
				t.Fatal(err)
			}
			if img.Format != tc.format || img.At(0, 0) != sample {
				t.Fatalf("format %s, pixel %#v", img.Format, img.At(0, 0))
			}
		})
	}
}
