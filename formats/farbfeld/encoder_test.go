package farbfeld

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestEncode16BitSubimage(t *testing.T) {
	src := image.NewNRGBA64(image.Rect(3, 5, 7, 7))
	src.SetNRGBA64(4, 5, color.NRGBA64{R: 0x1234, G: 0x5678, B: 0x9abc, A: 0xdef0})
	src.SetNRGBA64(4, 6, color.NRGBA64{R: 0xabcd, G: 0x2345, B: 0x6789})
	sub := src.SubImage(image.Rect(4, 5, 5, 7))
	format, err := picsetgo.ExportFormatByExtension(".ff")
	if err != nil || format.Format != "farbfeld" || format.MaxBitDepth != 16 || !format.SupportsPartialAlpha {
		t.Fatalf("unexpected exporter: %+v, %v", format, err)
	}
	data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: sub}, format.Format, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte("farbfeld\x00\x00\x00\x01\x00\x00\x00\x02" +
		"\x12\x34\x56\x78\x9a\xbc\xde\xf0\xab\xcd\x23\x45\x67\x89\x00\x00")
	if !bytes.Equal(data, want) {
		t.Fatalf("wire bytes %x, want %x", data, want)
	}
}

func TestEncodeExpandsStraight8BitChannelsExactly(t *testing.T) {
	src := image.NewPaletted(image.Rect(0, 0, 2, 1), color.Palette{
		color.NRGBA{R: 1, G: 128, B: 254, A: 3},
		&color.NRGBA{R: 4, G: 7, B: 23},
	})
	src.SetColorIndex(1, 0, 1)
	data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, "farbfeld", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte("\x01\x01\x80\x80\xfe\xfe\x03\x03\x04\x04\x07\x07\x17\x17\x00\x00")
	if !bytes.Equal(data[16:], want) {
		t.Fatalf("wire pixels %x, want %x", data[16:], want)
	}
}
