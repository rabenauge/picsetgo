package ico

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestEncodeRenditions(t *testing.T) {
	for _, tc := range []struct {
		name   string
		bounds image.Rectangle
		color  color.NRGBA
	}{
		{"opaque square", image.Rect(2, 4, 18, 20), color.NRGBA{B: 255, A: 255}},
		{"translucent wide", image.Rect(-8, 3, 24, 19), color.NRGBA{R: 255, A: 128}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := image.NewNRGBA(tc.bounds)
			draw.Draw(src, tc.bounds, image.NewUniform(tc.color), image.Point{}, draw.Src)
			data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, "ico", nil)
			if err != nil {
				t.Fatal(err)
			}
			sizes := []int{16, 24, 32, 48, 64, 128, 256}
			offset := 6 + 16*len(sizes)
			if len(data) < offset || !bytes.Equal(data[:6], []byte{0, 0, 1, 0, byte(len(sizes)), 0}) {
				t.Fatal("invalid ICO header")
			}
			for i, side := range sizes {
				entry := data[6+i*16:][:16]
				if !bytes.Equal(entry[:8], []byte{byte(side), byte(side), 0, 0, 1, 0, 32, 0}) || int(binary.LittleEndian.Uint32(entry[12:])) != offset {
					t.Fatalf("invalid %dpx directory entry: %x", side, entry)
				}
				length := int(binary.LittleEndian.Uint32(entry[8:12]))
				if length < 26 || length > len(data)-offset {
					t.Fatalf("invalid %dpx payload length %d", side, length)
				}
				payload := data[offset : offset+length]
				offset += length
				if payload[24] != 8 || payload[25] != 6 {
					t.Fatalf("%dpx PNG must use 8-bit RGBA", side)
				}
				img, err := png.Decode(bytes.NewReader(payload))
				if err != nil {
					t.Fatal(err)
				}
				if img.Bounds() != image.Rect(0, 0, side, side) || color.NRGBAModel.Convert(img.At(side/2, side/2)) != tc.color {
					t.Fatalf("incorrect %dpx rendition", side)
				}
				if tc.bounds.Dx() != tc.bounds.Dy() {
					for _, y := range []int{side/4 - 1, 3 * side / 4} {
						if _, _, _, a := img.At(side/2, y).RGBA(); a != 0 {
							t.Fatalf("%dpx padding at y=%d has alpha %d", side, y, a)
						}
					}
				}
			}
			if offset != len(data) {
				t.Fatal("unexpected data after last rendition")
			}
		})
	}
}
