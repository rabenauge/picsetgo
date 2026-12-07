package cameraraw

import (
	"bytes"
	"context"
	"encoding/binary"
	"testing"
)

func appSegment(tag byte, data []byte) []byte {
	n := len(data) + 2
	return append([]byte{0xff, tag, byte(n >> 8), byte(n)}, data...)
}
func taggedJPEG(w, h int, profile string) []byte {
	jpeg := sampleJPEG(w, h)
	b := append([]byte{255, 216}, appSegment(0xe2, append([]byte("ICC_PROFILE\x00\x01\x01"), profile...))...)
	resource := []byte("Photoshop 3.0\x008BIM\x04\x04\x00\x00\x00\x00\x00\x03xyz\x00")
	b = append(b, appSegment(0xed, resource)...)
	exif := make([]byte, 26)
	copy(exif, "II*\x00\x08")
	binary.LittleEndian.PutUint16(exif[8:], 1)
	copy(exif[10:], []byte{0x12, 1, 3, 0, 1, 0, 0, 0, 6, 0, 0, 0})
	b = append(b, appSegment(0xe1, append([]byte("Exif\x00\x00"), exif...))...)
	return append(b, jpeg[2:]...)
}
func TestSelectedPreviewMetadataAndStoredOrientation(t *testing.T) {
	a, b := taggedJPEG(4, 3, "small"), taggedJPEG(30, 20, "large")
	buf := append(bytes.Clone(a), b...)
	for _, small := range []bool{false, true} {
		d := &document{format: "dng", candidates: []candidate{{kind: "jpeg", offset: 0, length: int64(len(a))}, {kind: "jpeg", offset: int64(len(a)), length: int64(len(b))}}}
		s, _ := newSource(context.Background(), bytes.NewReader(buf), int64(len(buf)))
		img, err := loadPreview(s, d, request{small: small})
		if err != nil {
			t.Fatal(err)
		}
		profile, w := "large", 30
		if small {
			profile, w = "small", 4
		}
		got, _ := img.Meta["iptc"].([]byte)
		if img.Bounds().Dx() != w || img.Meta["orientation"] != 6 || img.Meta["previewOrientation"] != 6 || string(img.Meta["iccProfile"].([]byte)) != profile || string(got) != "xyz" {
			t.Fatalf("metadata or orientation mismatch: %+v", img.Meta)
		}
	}
}

func TestProgressiveJPEGWorkIncludesCoefficientPlanes(t *testing.T) {
	// Only a frame header is needed to calculate the allocation bound.
	// This 4:4:4 three-channel frame requires three component planes.
	header := []byte{0xff, 0xd8, 0xff, 0xc2, 0, 17, 8, 0, 16, 0, 16, 3, 1, 0x11, 0, 2, 0x11, 0, 3, 0x11, 0}
	s, _ := newSource(context.Background(), bytes.NewReader(header), int64(len(header)))
	got, err := jpegWorkBytes(s)
	if err != nil || got != 16*16*(3*5+4) {
		t.Fatalf("progressive frame bound %d, %v", got, err)
	}
}
