package webp

import (
	"encoding/base64"
	"image/color"
	"testing"
)

const staticAlphaWebPBase64 = "UklGRiAAAABXRUJQVlA4TBMAAAAvAQAAEA8w//sfD/wPBxWI6H8AAA=="

func TestDecoderMatch(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want bool
	}{
		{name: "webp", data: []byte{'R', 'I', 'F', 'F', 4, 0, 0, 0, 'W', 'E', 'B', 'P'}, want: true},
		{name: "short", data: []byte("RIFF")},
		{name: "not RIFF", data: []byte("NOPE\x04\x00\x00\x00WEBP")},
		{name: "other RIFF form", data: []byte("RIFF\x04\x00\x00\x00WAVE")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Decoder{}).Match(tt.data); got != tt.want {
				t.Fatalf("Match() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDecoderFormatInfo(t *testing.T) {
	info := (Decoder{}).FormatInfo()
	if info.Format != "webp" {
		t.Fatalf("format = %q, want webp", info.Format)
	}
	if len(info.Extensions) != 1 || info.Extensions[0] != ".webp" {
		t.Fatalf("extensions = %#v, want [.webp]", info.Extensions)
	}
	if len(info.MimeTypes) != 1 || info.MimeTypes[0] != "image/webp" {
		t.Fatalf("MIME types = %#v, want [image/webp]", info.MimeTypes)
	}
}

func TestDecodeStaticWebP(t *testing.T) {
	got, err := (Decoder{}).Decode(mustDecodeBase64(t, staticAlphaWebPBase64))
	if err != nil {
		t.Fatal(err)
	}
	if got.Format != "webp" {
		t.Fatalf("format = %q, want webp", got.Format)
	}
	if got.Bounds().Dx() != 2 || got.Bounds().Dy() != 1 {
		t.Fatalf("bounds = %v, want 2x1", got.Bounds())
	}
	if got.Meta["width"] != 2 || got.Meta["height"] != 1 {
		t.Fatalf("metadata = %#v, want width 2 and height 1", got.Meta)
	}
	if px := color.NRGBAModel.Convert(got.Image.At(0, 0)).(color.NRGBA); px != (color.NRGBA{R: 255, A: 255}) {
		t.Fatalf("pixel 0 = %#v, want opaque red", px)
	}
	if px := color.NRGBAModel.Convert(got.Image.At(1, 0)).(color.NRGBA); px != (color.NRGBA{G: 255, A: 128}) {
		t.Fatalf("pixel 1 = %#v, want half-transparent green", px)
	}
}

func TestDecodeRejectsMalformedWebP(t *testing.T) {
	if _, err := (Decoder{}).Decode([]byte("RIFF\x04\x00\x00\x00WEBP")); err == nil {
		t.Fatal("Decode accepted malformed WebP data")
	}
}

func mustDecodeBase64(t *testing.T, encoded string) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
