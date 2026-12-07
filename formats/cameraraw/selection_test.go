package cameraraw

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func sampleJPEG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{128, 0, 0, 255})
	var out bytes.Buffer
	jpeg.Encode(&out, img, nil)
	return out.Bytes()
}
func TestSelectionAndDamagedPreferred(t *testing.T) {
	small, medium, big := sampleJPEG(8, 4), sampleJPEG(64, 32), sampleJPEG(128, 64)
	// Keep the frame header but truncate the scan.
	sos := bytes.Index(big, []byte{0xff, 0xda}) + 2
	big = big[:sos+int(binary.BigEndian.Uint16(big[sos:]))]
	b := append(append(bytes.Clone(small), medium...), big...)
	for _, tc := range []struct {
		q    request
		w    int
		warn bool
	}{{request{}, 64, true}, {request{small: true}, 8, false}, {request{small: true, w: 16, h: 16}, 64, false}} {
		s, _ := newSource(context.Background(), bytes.NewReader(b), int64(len(b)))
		doc := &document{format: "dng", candidates: []candidate{{kind: "jpeg", offset: 0, length: int64(len(small))}, {kind: "jpeg", offset: int64(len(small)), length: int64(len(medium))}, {kind: "jpeg", offset: int64(len(small) + len(medium)), length: int64(len(big))}}}
		got, err := loadPreview(s, doc, tc.q)
		if err != nil || got.Bounds().Dx() != tc.w || (len(got.Warnings) > 0) != tc.warn {
			t.Fatalf("request %+v: %v, %v", tc.q, got, err)
		}
	}
}
func TestCameraNoPreview(t *testing.T) {
	s, _ := newSource(context.Background(), bytes.NewReader(nil), 0)
	_, err := loadPreview(s, &document{format: "dng"}, request{})
	if !errors.Is(err, ErrNoPreview) {
		t.Fatal(err)
	}
}
