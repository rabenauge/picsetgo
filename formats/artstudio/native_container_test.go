package artstudio

import (
	"bytes"
	"image/color"
	"testing"
)

// A native Art Studio file emitted by pixelEdith has a two-byte load
// address, 8000 bitmap bytes, 1000 screen bytes and a seven-byte trailer.
// The trailer must not be mistaken for the single border byte used by
// other supported HiRes layouts.
func TestDecodeNativeArtStudioContainer(t *testing.T) {
	data := make([]byte, 9009)
	data[0], data[1] = 0x00, 0x20
	data[2] = 0x80
	data[8002] = 0x16
	copy(data[9002:], []byte{0x08, 0x10, 0x20, 0x30, 0x40, 0x50, 0x60})
	original := bytes.Clone(data)

	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatalf("Decode native Art Studio container: %v", err)
	}
	if img.Bounds().Dx() != 320 || img.Bounds().Dy() != 200 {
		t.Fatalf("bounds = %v, want 320x200", img.Bounds())
	}
	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{255, 255, 255, 255}) {
		t.Fatalf("first pixel = %v, want opaque white", got)
	}
	if got := color.NRGBAModel.Convert(img.At(1, 0)); got != (color.NRGBA{0, 0, 170, 255}) {
		t.Fatalf("second pixel = %v, want opaque blue", got)
	}
	if img.Meta["loadAddress"] != "$2000" {
		t.Fatalf("loadAddress = %v", img.Meta["loadAddress"])
	}
	if img.Meta["hasBorder"] != false || img.Meta["borderColor"] != -1 {
		t.Fatalf("native trailer interpreted as border: %v", img.Meta)
	}
	trailer, ok := img.Meta["trailer"].([]byte)
	if !ok || !bytes.Equal(trailer, []byte{0x08, 0x10, 0x20, 0x30, 0x40, 0x50, 0x60}) {
		t.Fatalf("trailer = %v, want all seven original bytes", img.Meta["trailer"])
	}
	if !bytes.Equal(data, original) {
		t.Fatal("Decode changed its input")
	}
	data[9002] = 0xff
	if trailer[0] != 0x08 {
		t.Fatal("decoded trailer aliases the caller's input")
	}
}

func TestNativeArtStudioContainerRequiresLoadAddress(t *testing.T) {
	data := make([]byte, 9009)
	data[0], data[1] = 0x34, 0x12
	if (Decoder{}).Match(data) {
		t.Fatal("native Art Studio length accepted with an unrelated load address")
	}
	if img, err := (Decoder{}).Decode(data); err == nil || img != nil {
		t.Fatalf("Decode = (%v, %v), want nil and an error", img, err)
	}
}
