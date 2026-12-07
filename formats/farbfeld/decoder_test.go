package farbfeld

import (
	"encoding/binary"
	"testing"
)

func TestDecodeSmall(t *testing.T) {
	// Create a 2x1 farbfeld image: two pixels, red and green, opaque.
	header := []byte("farbfeld")
	w := make([]byte, 4)
	h := make([]byte, 4)
	binary.BigEndian.PutUint32(w, 2)
	binary.BigEndian.PutUint32(h, 1)
	buf := append(append(header, w...), h...)
	// pixel 1: red (0xffff,0x0000,0x0000,0xffff)
	buf = append(buf, 0xff, 0xff, 0x00, 0x00, 0x00, 0x00, 0xff, 0xff)
	// pixel 2: green (0x0000,0xffff,0x0000,0xffff)
	buf = append(buf, 0x00, 0x00, 0xff, 0xff, 0x00, 0x00, 0xff, 0xff)

	img, err := Decoder{}.Decode(buf)
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "farbfeld" {
		t.Fatalf("unexpected format: %s", img.Format)
	}
	if img.Bounds().Dx() != 2 || img.Bounds().Dy() != 1 {
		t.Fatalf("unexpected bounds: %v", img.Bounds())
	}
}

func TestDecodeRejectsOversizedDimensions(t *testing.T) {
	header := []byte("farbfeld")
	w := make([]byte, 4)
	h := make([]byte, 4)
	binary.BigEndian.PutUint32(w, 100_001)
	binary.BigEndian.PutUint32(h, 1_001)
	buf := append(append(header, w...), h...)

	if _, err := (Decoder{}).Decode(buf); err == nil {
		t.Fatal("Decode accepted oversized dimensions")
	}
}
