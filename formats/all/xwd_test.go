package all_test

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"testing"
	"testing/iotest"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
)

func TestXWDImportsThroughRegistry(t *testing.T) {
	// This XWD file also matches the 960-byte Atari Graphics 0 screen dump length.
	data := make([]byte, 960)
	header := []uint32{104, 7, 2, 24, 107, 2, 0, 0, 32, 0, 32, 32, 428, 4,
		0xff0000, 0xff00, 0xff, 8, 256, 0, 107, 2}
	for i, field := range header {
		binary.BigEndian.PutUint32(data[i*4:], field)
	}
	copy(data[100:], "win\x00")
	copy(data[104:], []byte{0x31, 0x52, 0xb2, 0x00})

	for _, decode := range []func([]byte) (*picsetgo.Image, error){
		picsetgo.Decode,
		func(data []byte) (*picsetgo.Image, error) {
			return picsetgo.DecodeReader(iotest.OneByteReader(bytes.NewReader(data)))
		},
	} {
		img, err := decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if img.Format != "xwd" || img.Bounds() != image.Rect(0, 0, 107, 2) || img.Meta["windowName"] != "win" {
			t.Fatalf("decoded %s %v with metadata %v", img.Format, img.Bounds(), img.Meta)
		}
		if got := color.RGBAModel.Convert(img.At(0, 0)); got != (color.RGBA{R: 0xb2, G: 0x52, B: 0x31, A: 0xff}) {
			t.Fatalf("incorrect first pixel: %v", got)
		}
	}
}
