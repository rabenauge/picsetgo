package pcx

import (
	"encoding/binary"
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestDecodeRGB24RowPaddingAndOrigin(t *testing.T) {
	header := makePCXHeader(5, 1, 8, 3, 1, 2, nil)
	// A nonzero source origin still produces a zero-based decoded image.
	binary.LittleEndian.PutUint16(header[4:6], 10)
	binary.LittleEndian.PutUint16(header[6:8], 20)
	binary.LittleEndian.PutUint16(header[8:10], 10)
	binary.LittleEndian.PutUint16(header[10:12], 21)
	// Each one-byte color plane has one padding byte, independently per row.
	data := append(header, 10, 99, 20, 99, 30, 99, 40, 99, 50, 99, 60, 99)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 1, 2) {
		t.Fatalf("bounds = %v", img.Bounds())
	}
	for y, want := range []color.NRGBA{{10, 20, 30, 255}, {40, 50, 60, 255}} {
		if got := color.NRGBAModel.Convert(img.Image.At(0, y)).(color.NRGBA); got != want {
			t.Errorf("pixel(0,%d) = %v, want %v", y, got, want)
		}
	}
}

func TestDecodeRejectsMalformedPCX(t *testing.T) {
	cases := []struct {
		name    string
		change  func([]byte)
		raster  []byte
		message string
	}{
		{"inverted x bounds", func(h []byte) { binary.LittleEndian.PutUint16(h[4:6], 2) }, nil, "invalid PCX dimensions"},
		{"inverted y bounds", func(h []byte) { binary.LittleEndian.PutUint16(h[6:8], 2) }, nil, "invalid PCX dimensions"},
		{"zero stride", func(h []byte) { binary.LittleEndian.PutUint16(h[66:68], 0) }, nil, "invalid PCX bytes per line"},
		{"short stride", func(h []byte) { binary.LittleEndian.PutUint16(h[66:68], 1) }, nil, "need at least 2"},
		{"oversized image", func(h []byte) {
			binary.LittleEndian.PutUint16(h[8:10], 65535)
			binary.LittleEndian.PutUint16(h[10:12], 65535)
		}, nil, "image dimensions"},
		{"missing raster", nil, nil, "raster output too short"},
		{"short raster", nil, []byte{1}, "raster output too short"},
		{"run without value", nil, []byte{0xc2}, "RLE run missing value byte"},
		{"short run", nil, []byte{0xc1, 42}, "raster output too short"},
		{"unsupported planes", func(h []byte) { h[65] = 2 }, []byte{1, 2, 3, 4}, "unsupported PCX layout"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			header := makePCXHeader(5, 1, 8, 1, 2, 1, nil)
			if tc.change != nil {
				tc.change(header)
			}
			img, err := (Decoder{}).Decode(append(header, tc.raster...))
			if err == nil || img != nil {
				t.Fatalf("Decode = (%v, %v), want nil image and error", img, err)
			}
			if !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("error = %q, want %q", err, tc.message)
			}
		})
	}
}
