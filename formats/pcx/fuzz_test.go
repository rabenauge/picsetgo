package pcx

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func FuzzDecode(f *testing.F) {
	f.Add([]byte{0x0a})
	f.Add(append(makePCXHeader(5, 1, 8, 1, 2, 1, nil), 16, 17))
	f.Add(append(makePCXHeader(5, 1, 8, 3, 2, 1, nil), 10, 20, 30, 40, 50, 60))
	f.Add(append(makePCXHeader(5, 1, 1, 1, 9, 2, nil), 0x80, 0, 0x40, 0))
	f.Add(append(makePCXHeader(5, 1, 4, 1, 4, 1, nil), 0x16, 0xc1, 0xef))
	f.Add(append(makePCXHeader(5, 1, 8, 1, 64, 1, nil), 0xff, 0xc0, 0xc1, 0xff))
	indexed := append(makePCXHeader(5, 1, 8, 1, 2, 1, nil), 0, 1, 0x0c)
	f.Add(append(indexed, makeVGAPalette()...))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 65536 {
			t.Skip()
		}
		var width, height int
		if len(data) >= headerSize {
			xmin := uint64(binary.LittleEndian.Uint16(data[4:6]))
			ymin := uint64(binary.LittleEndian.Uint16(data[6:8]))
			xmax := uint64(binary.LittleEndian.Uint16(data[8:10]))
			ymax := uint64(binary.LittleEndian.Uint16(data[10:12]))
			if xmax >= xmin && ymax >= ymin {
				w, h := xmax-xmin+1, ymax-ymin+1
				// Bound both rendered pixels and decompressed planes independently.
				// Deterministic tests cover rejection at the production limits.
				rowBytes := uint64(binary.LittleEndian.Uint16(data[66:68]))
				if w*h > 4096 || h*uint64(data[65])*rowBytes > 65536 {
					t.Skip()
				}
				width, height = int(w), int(h)
			}
		}
		original := bytes.Clone(data)
		decoded, err := (Decoder{}).Decode(data)
		if !bytes.Equal(data, original) {
			t.Fatal("Decode mutated input")
		}
		if err != nil {
			if decoded != nil {
				t.Fatal("failed decode returned an image")
			}
			return
		}
		if decoded == nil || decoded.Image == nil || decoded.Bounds().Empty() {
			t.Fatal("invalid successful decode")
		}
		if decoded.Format != "pcx" || decoded.Bounds() != image.Rect(0, 0, width, height) {
			t.Fatalf("format=%q bounds=%v, want %dx%d", decoded.Format, decoded.Bounds(), width, height)
		}
		encoded, err := picsetgo.EncodePNG(decoded)
		if err != nil {
			t.Fatal(err)
		}
		exported, err := png.Decode(bytes.NewReader(encoded))
		if err != nil {
			t.Fatal(err)
		}
		if exported.Bounds() != decoded.Bounds() {
			t.Fatal("PNG changed image bounds")
		}
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				want := color.NRGBAModel.Convert(decoded.Image.At(x, y))
				if got := color.NRGBAModel.Convert(exported.At(x, y)); got != want {
					t.Fatalf("PNG pixel(%d,%d)=%v, want %v", x, y, got, want)
				}
			}
		}
	})
}
