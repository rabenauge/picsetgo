package farbfeld

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func farbfeldTestFile(width, height uint32, pixels ...color.NRGBA64) []byte {
	data := []byte("farbfeld")
	data = binary.BigEndian.AppendUint32(data, width)
	data = binary.BigEndian.AppendUint32(data, height)
	for _, p := range pixels {
		for _, channel := range []uint16{p.R, p.G, p.B, p.A} {
			data = binary.BigEndian.AppendUint16(data, channel)
		}
	}
	return data
}

func TestDecodePreserves16BitChannelsThroughPNG(t *testing.T) {
	// Distinct low bytes catch truncation, byte swaps and accidental premultiplication.
	pixels := []color.NRGBA64{
		{0x1234, 0x5678, 0x9abc, 0xffff},
		{0xfedc, 0x9876, 0x5432, 0x8001},
		{0xabcd, 0x2345, 0x6789, 0},
		{1, 0x00ff, 0x0100, 1},
	}
	data := farbfeldTestFile(2, 2, pixels...)
	original := bytes.Clone(data)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "farbfeld" || img.Bounds() != image.Rect(0, 0, 2, 2) {
		t.Fatalf("format=%q bounds=%v", img.Format, img.Bounds())
	}
	if img.Meta["width"] != 2 || img.Meta["height"] != 2 {
		t.Fatalf("metadata=%v", img.Meta)
	}
	encoded, err := picsetgo.EncodePNG(img)
	if err != nil {
		t.Fatal(err)
	}
	roundtrip, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	for name, decoded := range map[string]image.Image{"decoded": img.Image, "PNG": roundtrip} {
		t.Run(name, func(t *testing.T) {
			if decoded.Bounds() != image.Rect(0, 0, 2, 2) {
				t.Fatalf("bounds=%v", decoded.Bounds())
			}
			for i, want := range pixels {
				if got := color.NRGBA64Model.Convert(decoded.At(i%2, i/2)); got != want {
					t.Errorf("pixel(%d,%d)=%#v, want %#v", i%2, i/2, got, want)
				}
			}
		})
	}
	if !bytes.Equal(data, original) {
		t.Fatal("Decode or PNG export mutated source bytes")
	}
}

func TestDecodeOwnsPixelBuffer(t *testing.T) {
	want := color.NRGBA64{R: 0x1234, G: 0x5678, B: 0x9abc, A: 0x8001}
	data := farbfeldTestFile(1, 1, want)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	clear(data)
	if got := img.At(0, 0); got != want {
		t.Fatalf("pixel after clearing input = %v, want %v", got, want)
	}
}

func TestDecodeWarnsAboutTrailingBytes(t *testing.T) {
	data := append(farbfeldTestFile(1, 1, color.NRGBA64{A: 0xffff}), 0xde, 0xad)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(img.Warnings) != 1 || !strings.Contains(img.Warnings[0], "2 extra bytes") {
		t.Fatalf("warnings = %v, want a warning for two trailing bytes", img.Warnings)
	}
}

func TestDecodeRejectsTruncatedFarbfeld(t *testing.T) {
	data := farbfeldTestFile(2, 1, color.NRGBA64{A: 0xffff}, color.NRGBA64{R: 0xffff, A: 0xffff})
	for n := 0; n < len(data); n++ {
		t.Run(fmt.Sprintf("prefix=%d", n), func(t *testing.T) {
			img, err := (Decoder{}).Decode(data[:n])
			if err == nil || img != nil {
				t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
			}
		})
	}
}

func TestDecodeRejectsInvalidFarbfeldDimensions(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height uint32
		message       string
	}{
		{"zero width", 0, 1, "invalid dimensions"},
		{"zero height", 1, 0, "invalid dimensions"},
		{"pixel limit", 10001, 10000, "pixel limit"},
		{"pixel byte limit", 67108865, 1, "byte count"},
		{"header pushes bytes over limit", 67108864, 1, "byte count"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img, err := (Decoder{}).Decode(farbfeldTestFile(tc.width, tc.height))
			if err == nil || img != nil {
				t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
			}
			if !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("error=%q, want %q", err, tc.message)
			}
		})
	}
}
