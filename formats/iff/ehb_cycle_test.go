package iff

import (
	"bytes"
	"image/color"
	"image/gif"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestEHBCycleTracksBaseRegisters(t *testing.T) {
	for _, tc := range []struct {
		name    string
		masking byte
		cycle   testChunk
	}{
		{"CRNG", maskNone, testChunk{"CRNG", []byte{0, 0, 0x40, 0, 0, 1, 0, 1}}},
		{"CCRT with mask", maskHasMask, ccrtForTest(1, 0, 1, 0, 40000)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Pixels select register 0, its half-bright partner 32, and 33.
			body := make([]byte, 12)
			setPixelValue(body, 2, 6, 1, 32)
			setPixelValue(body, 2, 6, 2, 33)
			if tc.masking == maskHasMask {
				body = append(body, 0xc0, 0)
			}
			src := makeIFFBitmapForTestWithChunks(t, "ILBM", 3, 1, 6, tc.masking, 0, camgHalfBrite, 0,
				[]byte{255, 0, 0, 0, 255, 0}, []testChunk{tc.cycle}, body)
			img, err := picsetgo.Decode(src)
			if err != nil {
				t.Fatal(err)
			}
			data, err := picsetgo.EncodeGIF(img)
			if err != nil {
				t.Fatal(err)
			}
			g, err := gif.DecodeAll(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if len(g.Image) != 2 {
				t.Fatalf("got %d frames, want 2", len(g.Image))
			}
			want := [][3]color.RGBA{
				{{R: 255, A: 255}, {R: 127, A: 255}, {G: 127, A: 255}},
				{{G: 255, A: 255}, {G: 127, A: 255}, {R: 127, A: 255}},
			}
			for i, f := range g.Image {
				for x, c := range want[i] {
					if tc.masking == maskHasMask && x == 2 {
						c = color.RGBA{}
					}
					if got := color.RGBAModel.Convert(f.At(x, 0)); got != c {
						t.Fatalf("frame %d pixel %d = %v, want %v", i, x, got, c)
					}
				}
			}
		})
	}
}
