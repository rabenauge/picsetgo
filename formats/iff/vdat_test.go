package iff

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"strings"
	"testing"
)

func vdatTestPlane(commands []byte, words ...uint16) []byte {
	data := binary.BigEndian.AppendUint16(nil, uint16(2+len(commands)))
	data = append(data, commands...)
	if len(data)%2 != 0 {
		data = append(data, 0)
	}
	for _, word := range words {
		data = binary.BigEndian.AppendUint16(data, word)
	}
	return data
}

func vdatTestChunk(payload []byte) []byte {
	data := binary.BigEndian.AppendUint32([]byte("VDAT"), uint32(len(payload)))
	data = append(data, payload...)
	if len(payload)%2 != 0 {
		data = append(data, 0)
	}
	return data
}

func TestVDATCommandsAndVerticalWordOrder(t *testing.T) {
	for _, tc := range []struct {
		name     string
		commands []byte
		words    []uint16
		lit      []image.Point
	}{
		{"short literal", []byte{0xfc}, []uint16{0x8000, 0x4000, 0x2000, 0x1000}, []image.Point{{0, 0}, {1, 1}, {18, 0}, {19, 1}}},
		{"extended literal", []byte{0}, []uint16{4, 0x8000, 0x4000, 0x2000, 0x1000}, []image.Point{{0, 0}, {1, 1}, {18, 0}, {19, 1}}},
		{"short repeat", []byte{4}, []uint16{0x8000}, []image.Point{{0, 0}, {0, 1}, {16, 0}, {16, 1}}},
		{"extended repeat", []byte{1}, []uint16{4, 0x8000}, []image.Point{{0, 0}, {0, 1}, {16, 0}, {16, 1}}},
		{"mixed commands", []byte{0xff, 2, 0xff}, []uint16{0x8000, 0x4000, 0x1000}, []image.Point{{0, 0}, {1, 1}, {17, 0}, {19, 1}}},
		{"even command stream", []byte{0xfe, 0xfe}, []uint16{0x8000, 0x4000, 0x2000, 0x1000}, []image.Point{{0, 0}, {1, 1}, {18, 0}, {19, 1}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := vdatTestChunk(vdatTestPlane(tc.commands, tc.words...))
			data := makeIFFBitmapForTest(t, "ILBM", 32, 2, 1, 0, 2, []byte{0, 0, 0, 255, 255, 255}, body)
			original := bytes.Clone(data)
			img, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds() != image.Rect(0, 0, 32, 2) {
				t.Fatalf("bounds=%v", img.Bounds())
			}
			if img.Meta["compression"] != 2 {
				t.Fatalf("metadata=%v", img.Meta)
			}
			for y := 0; y < 2; y++ {
				for x := 0; x < 32; x++ {
					want := color.NRGBA{A: 255}
					for _, p := range tc.lit {
						if p == image.Pt(x, y) {
							want = color.NRGBA{255, 255, 255, 255}
						}
					}
					if got := color.NRGBAModel.Convert(img.Image.At(x, y)); got != want {
						t.Errorf("pixel(%d,%d)=%v, want %v", x, y, got, want)
					}
				}
			}
			if !bytes.Equal(data, original) {
				t.Fatal("Decode mutated input")
			}
		})
	}
}

func TestVDATColorPlanesMaskAndRowPadding(t *testing.T) {
	var body []byte
	// Each plane contains two word columns, stored from top to bottom.
	for _, words := range [][]uint16{
		{0x8000, 0x4000, 0x8000, 0},
		{0x8000, 0, 0, 0x8000},
		{0xffff, 0xffff, 0x8000, 0}, // Mask hides the final green pixel.
	} {
		body = append(body, vdatTestChunk(vdatTestPlane([]byte{0xfc}, words...))...)
	}
	data := makeIFFBitmapForTestWithMasking(t, "ILBM", 17, 2, 2, 1, 0, 0, 2, []byte{0, 0, 0, 255, 0, 0, 0, 255, 0, 0, 0, 255}, body)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 17, 2) {
		t.Fatalf("bounds=%v", img.Bounds())
	}
	special := map[image.Point]color.NRGBA{
		{0, 0}: {0, 0, 255, 255}, {16, 0}: {255, 0, 0, 255},
		{1, 1}: {255, 0, 0, 255}, {16, 1}: {0, 255, 0, 0},
	}
	for y := 0; y < 2; y++ {
		for x := 0; x < 17; x++ {
			want, ok := special[image.Pt(x, y)]
			if !ok {
				want = color.NRGBA{A: 255}
			}
			if got := color.NRGBAModel.Convert(img.Image.At(x, y)); got != want {
				t.Errorf("pixel(%d,%d)=%v, want %v", x, y, got, want)
			}
		}
	}
}

func TestVDATRejectsMalformedPlaneStreams(t *testing.T) {
	for _, tc := range []struct {
		name    string
		payload []byte
		message string
	}{
		{"no command size", nil, "missing command-stream size"},
		{"partial command size", []byte{0}, "missing command-stream size"},
		{"command end before header", []byte{0, 1}, "invalid command-stream end"},
		{"command end beyond data", []byte{0, 5, 0, 0}, "invalid command-stream end"},
		{"missing alignment byte", []byte{0, 3, 0xff}, "missing word data stream"},
		{"extended literal missing count", vdatTestPlane([]byte{0}), "word data stream is truncated"},
		{"extended literal missing value", vdatTestPlane([]byte{0}, 2, 0x8000), "word data stream is truncated"},
		{"extended repeat missing count", vdatTestPlane([]byte{1}), "word data stream is truncated"},
		{"extended repeat missing value", vdatTestPlane([]byte{1}, 2), "word data stream is truncated"},
		{"short literal missing value", vdatTestPlane([]byte{0xfe}, 0x8000), "word data stream is truncated"},
		{"short repeat missing value", vdatTestPlane([]byte{2}), "word data stream is truncated"},
		{"extended literal too long", vdatTestPlane([]byte{0}, 3, 1, 2, 3), "exceeds expected size"},
		{"extended repeat too long", vdatTestPlane([]byte{1}, 3, 0x8000), "exceeds expected size"},
		{"short literal too long", vdatTestPlane([]byte{0xfd}, 1, 2, 3), "exceeds expected size"},
		{"short repeat too long", vdatTestPlane([]byte{3}, 0x8000), "exceeds expected size"},
		{"output too short", vdatTestPlane([]byte{0xff}, 0x8000), "has 2 bytes, need 4"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := makeIFFBitmapForTest(t, "ILBM", 16, 2, 1, 0, 2, nil, vdatTestChunk(tc.payload))
			img, err := (Decoder{}).Decode(data)
			if err == nil || img != nil {
				t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
			}
			if !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("error=%q, want %q", err, tc.message)
			}
		})
	}
}

func TestVDATRejectsMalformedChunks(t *testing.T) {
	valid := vdatTestChunk(vdatTestPlane([]byte{2}, 0x8000))
	wrongID := bytes.Clone(valid)
	copy(wrongID, "JUNK")
	tooLarge := bytes.Clone(valid)
	binary.BigEndian.PutUint32(tooLarge[4:8], 0xffffffff)
	// An odd-sized payload needs its own pad inside BODY; IFF's outer pad
	// cannot substitute for the missing nested VDAT pad.
	odd := vdatTestChunk(append(vdatTestPlane([]byte{2}, 0x8000), 0))
	for _, tc := range []struct {
		name    string
		body    []byte
		planes  int
		message string
	}{
		{"partial chunk header", valid[:7], 1, "has 0 planes, need 1"},
		{"wrong chunk type", wrongID, 1, "expected VDAT chunk"},
		{"truncated payload", valid[:len(valid)-1], 1, "truncated or too large"},
		{"oversized chunk", tooLarge, 1, "truncated or too large"},
		{"missing second plane", valid, 2, "has 1 planes, need 2"},
		{"missing nested padding", odd[:len(odd)-1], 1, "missing its pad byte"},
		{"extra chunk", append(bytes.Clone(valid), valid...), 1, "trailing bytes"},
		{"trailing byte", append(bytes.Clone(valid), 0), 1, "trailing bytes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := makeIFFBitmapForTest(t, "ILBM", 16, 2, tc.planes, 0, 2, nil, tc.body)
			img, err := (Decoder{}).Decode(data)
			if err == nil || img != nil {
				t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
			}
			if !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("error=%q, want %q", err, tc.message)
			}
		})
	}
}
