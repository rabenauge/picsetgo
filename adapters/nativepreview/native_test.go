//go:build cgo

package nativepreview_test

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"testing"

	p "github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/adapters/nativepreview"
	_ "github.com/rabenauge/picsetgo/formats/jpeg"
	_ "github.com/rabenauge/picsetgo/formats/png"
)

func TestNativePreviewBudgets(t *testing.T) {
	jpeg, err := os.ReadFile("internal/jpegpreview/testdata/separate.jpg")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 120, 90))); err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{jpeg, buf.Bytes()} {
		opts := p.PreviewOptions{MaxWidth: 16, MaxHeight: 6, MaxPixels: 48, MaxDecodedBytes: 512, Reduce: nativepreview.Reduce}
		if _, err := p.DecodePreviewBytes(t.Context(), data, opts); !errors.Is(err, p.ErrDecodeLimit) {
			t.Fatal(err)
		}
		opts.MaxDecodedBytes = 1 << 20
		got, err := p.DecodePreviewBytes(t.Context(), data, opts)
		if err != nil || got.Bounds().Size() != image.Pt(8, 6) {
			t.Fatal(got, err)
		}
		opts.Reduce = nil
		if _, err := p.DecodePreviewBytes(t.Context(), data, opts); !errors.Is(err, p.ErrDecodeLimit) {
			t.Fatal(err)
		}
	}
}

func TestReducedJPEGOrientation(t *testing.T) {
	// This 120 × 90 JPEG has separate component scans, red on the left
	// and blue on the right. Insert orientation 6 before the JFIF marker.
	data, err := os.ReadFile("internal/jpegpreview/testdata/separate.jpg")
	if err != nil {
		t.Fatal(err)
	}
	header := []byte("\xff\xd8\xff\xe1\x00\x22Exif\x00\x00II\x2a\x00\x08\x00\x00\x00" +
		"\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00\x06\x00\x00\x00\x00\x00\x00\x00")
	tagged := append(header, data[2:]...)
	opts := p.PreviewOptions{
		AutoOrient: true, MaxWidth: 6, MaxHeight: 8, MaxPixels: 48,
		MaxDecodedBytes: 1 << 20, Reduce: nativepreview.Reduce,
	}
	got, err := p.DecodePreviewBytes(t.Context(), tagged, opts)
	if err != nil || got.Bounds().Size() != image.Pt(6, 8) {
		t.Fatalf("reduced portrait: %v, %v", got.Bounds(), err)
	}
	top, _, _, _ := got.At(3, 1).RGBA()
	_, _, bottom, _ := got.At(3, 6).RGBA()
	if top < 180*257 || bottom < 180*257 {
		t.Fatalf("expected red above blue, got %v and %v", got.At(3, 1), got.At(3, 6))
	}
	opts.Reduce = nil
	if _, err := p.DecodePreviewBytes(t.Context(), tagged, opts); !errors.Is(err, p.ErrDecodeLimit) {
		t.Fatalf("orientation bypassed full-raster limit: %v", err)
	}
}
