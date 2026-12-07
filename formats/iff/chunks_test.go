package iff

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestParseBorrowsBodyAndDecodedPixelsOwnTheirStorage(t *testing.T) {
	data := makeILBMForTest(t, 8, 1, 1, 0, []byte{0, 0, 0, 255, 255, 255}, []byte{0x80, 0})
	p, err := parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if &p.body[0] != &data[len(data)-2] {
		t.Fatal("parser copied the BODY payload")
	}
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	clear(data)
	if got := img.Image.(*image.Paletted).ColorIndexAt(0, 0); got != 1 {
		t.Fatalf("clearing the input changed pixel index to %d", got)
	}
}

func TestIFFBitmapSkipsOddUnknownChunkBeforeBody(t *testing.T) {
	data := makeIFFBitmapForTestWithChunks(t, "ILBM", 8, 1, 1, 0, 0, 0, 0,
		[]byte{0, 0, 0, 255, 255, 255},
		[]testChunk{{id: "JUNK", payload: []byte{0x11, 0x22, 0x33}}},
		[]byte{0x81, 0},
	)
	original := bytes.Clone(data)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 8, 1) {
		t.Fatalf("bounds = %v", img.Bounds())
	}
	for x := 0; x < 8; x++ {
		want := color.NRGBA{A: 255}
		if x == 0 || x == 7 {
			want = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		}
		if got := color.NRGBAModel.Convert(img.Image.At(x, 0)); got != want {
			t.Fatalf("pixel(%d,0) = %v, want %v", x, got, want)
		}
	}
	if !bytes.Equal(data, original) {
		t.Fatal("decode changed input")
	}
}

func TestIFFBitmapSkipsEmptyTrailingChunk(t *testing.T) {
	data := makeILBMForTest(t, 8, 1, 1, 0, nil, []byte{0x80, 0})
	data = append(data, 'J', 'U', 'N', 'K', 0, 0, 0, 0)
	binary.BigEndian.PutUint32(data[4:8], uint32(len(data)-8))
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Image.(*image.Paletted).ColorIndexAt(0, 0); got != 1 {
		t.Fatalf("first pixel index = %d, want 1", got)
	}
}

func TestIFFBitmapRejectsPartialChunkHeaderInsideFORM(t *testing.T) {
	valid := makeILBMForTest(t, 8, 1, 1, 0, []byte{0, 0, 0, 255, 255, 255}, []byte{0x80, 0})
	for count := 1; count < 8; count++ {
		data := append(bytes.Clone(valid), bytes.Repeat([]byte{0xaa}, count)...)
		binary.BigEndian.PutUint32(data[4:8], uint32(len(data)-8))
		original := bytes.Clone(data)
		img, err := (Decoder{}).Decode(data)
		if err == nil || img != nil || !strings.Contains(err.Error(), "incomplete IFF chunk header") {
			t.Fatalf("%d trailing bytes: Decode = (%v, %v), want incomplete header error", count, img, err)
		}
		if !bytes.Equal(data, original) {
			t.Fatal("failed decode changed input")
		}
	}
}
