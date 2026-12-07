package bmp

import (
	"encoding/binary"
	"fmt"
	"image/color"
	"testing"
)

var rlePalette = []byte{0, 0, 0, 0, 0, 0, 255, 0, 0, 255, 0, 0, 255, 0, 0, 0}

func TestRLEModes(t *testing.T) {
	// Expected indices top-to-bottom. Delta leaves unwritten pixels at index 0.
	wantIndices := []byte{0, 0, 1, 2, 3, 1, 2, 0, 2, 2, 2, 0, 0, 0, 0, 0, 1, 1, 1, 2, 3, 2, 1, 0}
	want := make([]color.NRGBA, len(wantIndices))
	colors := []color.NRGBA{{A: 255}, {R: 255, A: 255}, {G: 255, A: 255}, {B: 255, A: 255}}
	for i, index := range wantIndices {
		want[i] = colors[index]
	}
	for _, tc := range []struct {
		depth       int
		compression uint32
		stream      []byte
	}{
		{8, 1, []byte{
			3, 1, 0, 5, 2, 3, 2, 1, 0, 0, // encoded + odd absolute count with pad
			0, 0, 3, 2, // EOL + three green pixels
			0, 0, 0, 2, 2, 0, // EOL + horizontal delta
			0, 5, 1, 2, 3, 1, 2, 0, 0, 1, // absolute, padding, early EOB
		}},
		{4, 2, []byte{
			3, 0x11, 0, 5, 0x23, 0x21, 0x00, 0, // 3-byte literal + word pad
			0, 0, 3, 0x22,
			0, 0, 0, 2, 2, 0,
			0, 5, 0x12, 0x31, 0x20, 0, 0, 1,
		}},
	} {
		t.Run(fmt.Sprint(tc.depth), func(t *testing.T) {
			b := infoBMP(8, 3, tc.depth, tc.compression, 40, nil, rlePalette, tc.stream)
			assertPixels(t, b, 8, 3, want)
			binary.LittleEndian.PutUint32(b[34:38], 0) // permit unspecified BMP stream size
			assertPixels(t, b, 8, 3, want)
		})
	}
}

func TestRLEDeltaAndAlternatingRun(t *testing.T) {
	for _, tc := range []struct {
		depth       int
		compression uint32
		stream      []byte
	}{
		{4, 2, []byte{3, 0x12, 0, 2, 0, 2, 1, 0x30, 0, 1}},
		{8, 1, []byte{1, 1, 1, 2, 1, 1, 0, 2, 0, 2, 1, 3, 0, 1}},
	} {
		t.Run(fmt.Sprint(tc.depth), func(t *testing.T) {
			want := []color.NRGBA{
				{A: 255}, {A: 255}, {A: 255}, {B: 255, A: 255},
				{A: 255}, {A: 255}, {A: 255}, {A: 255},
				{R: 255, A: 255}, {G: 255, A: 255}, {R: 255, A: 255}, {A: 255},
			}
			assertPixels(t, infoBMP(4, 3, tc.depth, tc.compression, 40, nil, rlePalette, tc.stream), 4, 3, want)
		})
	}
}

func TestRLEAbsoluteAlignment(t *testing.T) {
	for _, tc := range []struct {
		name        string
		depth       int
		compression uint32
		stream      []byte
		want        []color.NRGBA
	}{
		{"RLE4 even bytes odd pixels", 4, 2, []byte{0, 3, 0x12, 0x3f, 1, 0x10, 0, 0, 0, 1}, []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 255}, {B: 255, A: 255}, {R: 255, A: 255}}},
		{"RLE8 even bytes", 8, 1, []byte{0, 4, 1, 2, 3, 1, 0, 0, 0, 1}, []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 255}, {B: 255, A: 255}, {R: 255, A: 255}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertPixels(t, infoBMP(4, 1, tc.depth, tc.compression, 40, nil, rlePalette, tc.stream), 4, 1, tc.want)
		})
	}
}

func TestRejectMalformedRLE(t *testing.T) {
	for _, depth := range []int{4, 8} {
		compression := uint32(1)
		validIndex := byte(1)
		if depth == 4 {
			compression = 2
			validIndex = 0x11
		}
		cases := map[string][]byte{
			"empty": {}, "short command": {1}, "no EOB": {1, validIndex},
			"run past row":    {9, validIndex, 0, 1},
			"run past height": {0, 0, 1, validIndex, 0, 1},
			"EOL past height": {0, 0, 0, 0, 0, 1},
			"delta short":     {0, 2, 1}, "delta x": {0, 2, 8, 0, 0, 1}, "delta y": {0, 2, 0, 1, 0, 1},
			"absolute short": {0, 5, 1}, "absolute past row": {0, 9, 1, 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 1},
			"palette index": {1, 0xff, 0, 1},
		}
		if depth == 4 {
			cases["absolute palette index"] = []byte{0, 3, 0x12, 0xf0, 0, 1}
			cases["missing absolute pad"] = []byte{0, 5, 0x12, 0x31, 0x20}
		} else {
			cases["absolute palette index"] = []byte{0, 3, 1, 2, 0xff, 0, 0, 1}
			cases["missing absolute pad"] = []byte{0, 3, 1, 2, 3}
		}
		for name, stream := range cases {
			t.Run(fmt.Sprintf("%d/%s", depth, name), func(t *testing.T) {
				if _, err := (Decoder{}).Decode(infoBMP(8, 1, depth, compression, 40, nil, rlePalette, stream)); err == nil {
					t.Fatal("accepted malformed RLE")
				}
			})
		}
		for _, name := range []string{"top-down", "wrong depth", "oversized image size", "short image size"} {
			t.Run(fmt.Sprintf("%d/%s", depth, name), func(t *testing.T) {
				b := infoBMP(1, 1, depth, compression, 40, nil, rlePalette, []byte{1, validIndex, 0, 1})
				switch name {
				case "top-down":
					binary.LittleEndian.PutUint32(b[22:26], 0xffffffff)
				case "wrong depth":
					binary.LittleEndian.PutUint16(b[28:30], 24)
				case "oversized image size":
					binary.LittleEndian.PutUint32(b[34:38], 0xffffffff)
				case "short image size":
					binary.LittleEndian.PutUint32(b[34:38], 2)
				}
				if _, err := (Decoder{}).Decode(b); err == nil {
					t.Fatal("accepted invalid RLE header")
				}
			})
		}
	}
}
