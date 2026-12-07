package iff

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestIFFBitmapHonorsDeclaredFORMSize(t *testing.T) {
	valid := makeILBMForTest(t, 8, 1, 1, 0, []byte{0, 0, 0, 255, 255, 255}, []byte{0x80, 0})
	formSize := binary.BigEndian.Uint32(valid[4:8])
	for _, tc := range []struct {
		name    string
		size    uint32
		message string
	}{
		{"size shorter than BODY", formSize - 1, "chunk BODY truncated"},
		{"size larger than input", formSize + 1, "IFF FORM is truncated"},
		{"size smaller than form type", 3, "invalid IFF FORM size"},
		{"maximum size", ^uint32(0), "IFF FORM is truncated"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := bytes.Clone(valid)
			binary.BigEndian.PutUint32(data[4:8], tc.size)
			original := bytes.Clone(data)
			img, err := (Decoder{}).Decode(data)
			if err == nil || img != nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("Decode = (%v, %v), want %q", img, err, tc.message)
			}
			if !bytes.Equal(data, original) {
				t.Fatal("failed decode changed input")
			}
		})
	}

	// Bytes after the declared FORM belong to a following top-level item.
	// The bitmap decoder must not use them as part of the first image.
	withTrailingByte := append(bytes.Clone(valid), 0xff)
	img, err := (Decoder{}).Decode(withTrailingByte)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 8, 1) {
		t.Fatalf("bounds = %v", img.Bounds())
	}
	for x := 0; x < 8; x++ {
		want := color.NRGBA{A: 255}
		if x == 0 {
			want = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		}
		if got := color.NRGBAModel.Convert(img.Image.At(x, 0)); got != want {
			t.Fatalf("pixel(%d,0) = %v, want %v", x, got, want)
		}
	}
}
