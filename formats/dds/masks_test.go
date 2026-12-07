package dds

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestDDSChannelMasksAndAlphaThroughPNG(t *testing.T) {
	rgb10a2 := binary.LittleEndian.AppendUint32(nil, 1<<30|512<<20|1<<10|1023)
	rgb10a2 = binary.LittleEndian.AppendUint32(rgb10a2, 2<<30|1023<<20|512<<10|1)
	for _, tc := range []struct {
		name                string
		bits, flags         uint32
		rMask, gMask, bMask uint32
		aMask               uint32
		pixels              []byte
		want                []color.NRGBA
	}{
		{
			name: "10:10:10:2 RGBA", bits: 32, flags: 0x41,
			rMask: 0x3ff00000, gMask: 0x000ffc00, bMask: 0x000003ff, aMask: 0xc0000000,
			pixels: rgb10a2,
			want:   []color.NRGBA{{R: 127, B: 255, A: 85}, {R: 255, G: 127, A: 170}},
		},
		{
			name: "24-bit RGB byte order from masks", bits: 24, flags: 0x40,
			rMask: 0x000000ff, gMask: 0x0000ff00, bMask: 0x00ff0000,
			pixels: []byte{1, 2, 3, 255, 128, 64},
			want:   []color.NRGBA{{R: 1, G: 2, B: 3, A: 255}, {R: 255, G: 128, B: 64, A: 255}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := buildDDS(2, 1, tc.bits, tc.rMask, tc.gMask, tc.bMask, tc.aMask, tc.pixels)
			binary.LittleEndian.PutUint32(data[80:84], tc.flags)
			original := bytes.Clone(data)
			decoded, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Bounds() != image.Rect(0, 0, 2, 1) || decoded.Meta["bitCount"] != tc.bits {
				t.Fatalf("bounds=%v metadata=%v", decoded.Bounds(), decoded.Meta)
			}
			encoded, err := picsetgo.EncodePNG(decoded)
			if err != nil {
				t.Fatal(err)
			}
			exported, err := png.Decode(bytes.NewReader(encoded))
			if err != nil {
				t.Fatal(err)
			}
			for stage, img := range map[string]image.Image{"decoded": decoded.Image, "PNG": exported} {
				for x, want := range tc.want {
					if got := color.NRGBAModel.Convert(img.At(x, 0)); got != want {
						t.Fatalf("%s pixel(%d,0) = %v, want %v", stage, x, got, want)
					}
				}
			}
			if !bytes.Equal(data, original) {
				t.Fatal("decode or export changed input")
			}
		})
	}
}
