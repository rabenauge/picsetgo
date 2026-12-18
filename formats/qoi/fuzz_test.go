package qoi

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func FuzzDecode(f *testing.F) {
	f.Add(qoiFile(1, 1, 0))
	f.Add(qoiFile(3, 1, 0xc0, 0xfe, 10, 20, 30, 53))
	f.Add(qoiFile(6, 1, 0xff, 10, 20, 30, 128, 0x72, 0xa5, 0x5a, 0xc1, 20))
	f.Add(qoiFile(31, 2, 0xfd))
	f.Add([]byte("qoif"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 65536 {
			t.Skip()
		}
		// Keep fuzz allocations bounded independently of the production limit.
		// Large dimensions and overflow are covered by deterministic tests.
		if len(b) >= 14 {
			w := uint64(binary.BigEndian.Uint32(b[4:8]))
			h := uint64(binary.BigEndian.Uint32(b[8:12]))
			if w*h > 4096 {
				t.Skip()
			}
		}
		decoded, err := (Decoder{}).Decode(b)
		if err != nil {
			return
		}
		if decoded == nil || decoded.Image == nil || decoded.Bounds().Empty() {
			t.Fatal("invalid successful decode")
		}
		reencoded, err := picsetgo.EncodeBytes(decoded, "qoi", nil)
		if err != nil {
			t.Fatal(err)
		}
		roundTrip, err := (Decoder{}).Decode(reencoded)
		if err != nil || roundTrip.Bounds() != decoded.Bounds() || reencoded[13] != b[13] {
			t.Fatalf("QOI round trip failed: %v", err)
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
				if got, want := roundTrip.At(x, y), decoded.At(x, y); got != want {
					t.Fatalf("QOI changed pixel(%d,%d): %v -> %v", x, y, want, got)
				}
				if got, want := color.NRGBAModel.Convert(out.At(x, y)), color.NRGBAModel.Convert(decoded.Image.At(x, y)); got != want {
					t.Fatalf("PNG changed pixel(%d,%d): %v -> %v", x, y, want, got)
				}
			}
		}
	})
}
