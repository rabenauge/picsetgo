package webp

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
	stdwebp "golang.org/x/image/webp"
)

func webpExtendedHeader(width, height uint32) []byte {
	data := []byte("RIFF\x16\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00")
	payload := make([]byte, 10)
	w, h := width-1, height-1
	copy(payload[4:7], []byte{byte(w), byte(w >> 8), byte(w >> 16)})
	copy(payload[7:10], []byte{byte(h), byte(h >> 8), byte(h >> 16)})
	return append(data, payload...)
}

func TestDecodeWebPAlphaSurvivesPNGExport(t *testing.T) {
	data := mustDecodeBase64(t, staticAlphaWebPBase64)
	original := bytes.Clone(data)
	img, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "webp" {
		t.Fatalf("format=%q", img.Format)
	}
	encoded, err := picsetgo.EncodePNG(img)
	if err != nil {
		t.Fatal(err)
	}
	out, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	if out.Bounds() != image.Rect(0, 0, 2, 1) {
		t.Fatalf("bounds=%v", out.Bounds())
	}
	for x, want := range []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 128}} {
		if got := color.NRGBAModel.Convert(out.At(x, 0)); got != want {
			t.Errorf("PNG pixel(%d,0)=%v, want %v", x, got, want)
		}
	}
	if !bytes.Equal(data, original) {
		t.Fatal("decode or export mutated input")
	}
}

func TestDecodeWebPRejectsTruncatedHeaders(t *testing.T) {
	data := mustDecodeBase64(t, staticAlphaWebPBase64)
	// The VP8L config ends at byte 25; every shorter prefix is incomplete.
	for n := 0; n < 25; n++ {
		t.Run(fmt.Sprintf("prefix=%d", n), func(t *testing.T) {
			img, err := (Decoder{}).Decode(data[:n])
			if err == nil || img != nil {
				t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
			}
		})
	}
}

func TestDecodeWebPPropagatesPixelDataErrors(t *testing.T) {
	lossless := mustDecodeBase64(t, staticAlphaWebPBase64)
	mismatch := append(webpExtendedHeader(1, 1), lossless[12:]...)
	binary.LittleEndian.PutUint32(mismatch[4:8], uint32(len(mismatch)-8))
	for name, data := range map[string][]byte{
		"VP8L header without pixels":         lossless[:25],
		"VP8X header without pixels":         webpExtendedHeader(2, 1),
		"canvas and image dimensions differ": mismatch,
	} {
		t.Run(name, func(t *testing.T) {
			// A valid config ensures the wrapper reaches the full decoding stage.
			if _, err := stdwebp.DecodeConfig(bytes.NewReader(data)); err != nil {
				t.Fatalf("fixture config: %v", err)
			}
			img, err := (Decoder{}).Decode(data)
			if err == nil || img != nil {
				t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
			}
		})
	}
}

func TestDecodeWebPEnforcesPixelLimitBeforeDecoding(t *testing.T) {
	lossless := mustDecodeBase64(t, staticAlphaWebPBase64)
	// VP8L uses 14 bits for each dimension minus one. Keep alpha/version bits.
	flags := binary.LittleEndian.Uint32(lossless[21:25]) & 0xf0000000
	binary.LittleEndian.PutUint32(lossless[21:25], flags|16383|(16383<<14))
	for name, data := range map[string][]byte{
		"VP8L": lossless,
		"VP8X": webpExtendedHeader(10001, 10000),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := stdwebp.DecodeConfig(bytes.NewReader(data)); err != nil {
				t.Fatalf("fixture config: %v", err)
			}
			img, err := (Decoder{}).Decode(data)
			if err == nil || img != nil {
				t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
			}
			if !strings.Contains(err.Error(), "pixel limit") {
				t.Fatalf("error=%q, want pixel-limit rejection before reading image data", err)
			}
		})
	}
}
