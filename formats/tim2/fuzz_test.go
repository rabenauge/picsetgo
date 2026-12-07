package tim2

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func FuzzDecode(f *testing.F) {
	f.Add([]byte("TIM2"))
	for _, alignment := range []int{16, 128} {
		f.Add(buildFile(alignment, buildPicture(2, 2, 3, 0, 0, bytes.Repeat([]byte{1, 2, 3, 64}, 4), nil, alignment)))
	}
	for _, imageType := range []byte{4, 5} {
		entries := 16
		if imageType == 5 {
			entries = 256
		}
		f.Add(buildFile(16, buildPicture(4, 2, imageType, 3, entries, make([]byte, 8), paletteBytes(3, entries), 16)))
	}
	f.Add(buildFile(16, mipmappedPicture()))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 65536 {
			t.Skip()
		}
		// The renderer only allocates the first picture. Bound its dimensions
		// independently of the production limits, without trusting its lengths.
		offset := 16
		if len(data) > 5 && data[5] == 1 {
			offset = 128
		}
		if len(data)-offset >= 48 {
			w := uint64(binary.LittleEndian.Uint16(data[offset+20:]))
			h := uint64(binary.LittleEndian.Uint16(data[offset+22:]))
			if w*h > 4096 {
				t.Skip()
			}
		}
		before := bytes.Clone(data)
		decoded, err := (Decoder{}).Decode(data)
		if !bytes.Equal(before, data) {
			t.Fatal("Decode modified input")
		}
		if err != nil {
			if decoded != nil {
				t.Fatal("non-nil image on error")
			}
			return
		}
		if decoded == nil || decoded.Image == nil || decoded.Format != "tim2" || decoded.Bounds().Empty() {
			t.Fatal("invalid successful decode")
		}
		encoded, err := picsetgo.EncodePNG(decoded)
		if err != nil {
			t.Fatal(err)
		}
		out, err := png.Decode(bytes.NewReader(encoded))
		if err != nil {
			t.Fatal(err)
		}
		if out.Bounds() != decoded.Bounds() {
			t.Fatal("PNG changed dimensions")
		}
		for y := 0; y < out.Bounds().Dy(); y++ {
			for x := 0; x < out.Bounds().Dx(); x++ {
				if got, want := color.NRGBAModel.Convert(out.At(x, y)), color.NRGBAModel.Convert(decoded.Image.At(x, y)); got != want {
					t.Fatalf("PNG changed pixel(%d,%d): %v -> %v", x, y, want, got)
				}
			}
		}
	})
}
