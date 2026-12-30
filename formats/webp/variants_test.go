package webp

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

// These small fixtures were encoded and checked with ImageMagick/libwebp.
// Lossy VP8 RGB conversion differs between libwebp and Go's decoder, so the
// tests check the visible color regions and exact alpha and PNG output.
const lossyVP8Base64 = "UklGRl4AAABXRUJQVlA4IFIAAABwAwCdASoIAAQAAIAIJagCdLoB+AH6gUoD8AK7/3AAEYHcmAAA/v9JZ/+9/yT/+qLerD79ye5js1nnkH/+6z//3o7K5GJyvGZWZsfKrz+3wAAA"
const extendedVP8XBase64 = "UklGRmYAAABXRUJQVlA4WAoAAAAQAAAABwAAAwAAQUxQSAoAAAABB1DAiAhERP8DVlA4IDYAAABQAgCdASoIAAQAAIAIJaACdLoB+AH6AfwAB5AA/vFyD/9yxjJ5+m/9yx//54mV9bav//PfQAA="

func TestDecodeVP8AndVP8XFixturesThroughPNG(t *testing.T) {
	for _, tc := range []struct {
		name, encoded, chunk string
		alpha                uint8
	}{
		{"lossy VP8", lossyVP8Base64, "VP8 ", 255},
		{"extended VP8X with alpha", extendedVP8XBase64, "VP8X", 128},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := mustDecodeBase64(t, tc.encoded)
			if string(data[12:16]) != tc.chunk {
				t.Fatalf("fixture chunk = %q, want %q", data[12:16], tc.chunk)
			}
			original := bytes.Clone(data)
			decoded, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Format != "webp" || decoded.Bounds() != image.Rect(0, 0, 8, 4) || decoded.Meta["width"] != 8 || decoded.Meta["height"] != 4 {
				t.Fatalf("format=%q bounds=%v metadata=%v", decoded.Format, decoded.Bounds(), decoded.Meta)
			}
			encodedPNG, err := picsetgo.EncodePNG(decoded)
			if err != nil {
				t.Fatal(err)
			}
			exported, err := png.Decode(bytes.NewReader(encodedPNG))
			if err != nil {
				t.Fatal(err)
			}
			for y := 0; y < 4; y++ {
				for x := 0; x < 8; x++ {
					got := color.NRGBAModel.Convert(decoded.Image.At(x, y)).(color.NRGBA)
					if got.A != tc.alpha {
						t.Fatalf("pixel(%d,%d) alpha = %d, want %d", x, y, got.A, tc.alpha)
					}
					if tc.chunk == "VP8X" {
						if int(got.G)-int(got.R) < 200 || int(got.G)-int(got.B) < 200 {
							t.Fatalf("pixel(%d,%d) = %v, want green", x, y, got)
						}
					} else if x < 4 {
						if int(got.R)-int(got.G) < 100 || int(got.R)-int(got.B) < 100 {
							t.Fatalf("pixel(%d,%d) = %v, want red-dominant", x, y, got)
						}
					} else if int(got.B)-int(got.R) < 100 || int(got.B)-int(got.G) < 100 {
						t.Fatalf("pixel(%d,%d) = %v, want blue-dominant", x, y, got)
					}
					if pngPixel := color.NRGBAModel.Convert(exported.At(x, y)); pngPixel != got {
						t.Fatalf("PNG pixel(%d,%d) = %v, decoded = %v", x, y, pngPixel, got)
					}
				}
			}
			if !bytes.Equal(data, original) {
				t.Fatal("decode or export changed input")
			}
		})
	}
}

func TestPaddedStorageLimits(t *testing.T) {
	for encoded, n := range map[string]int{lossyVP8Base64: 384, extendedVP8XBase64: 416} {
		b := mustDecodeBase64(t, encoded)
		if _, err := picsetgo.DecodeWithLimits(b, picsetgo.DecodeLimits{MaxDecodedBytes: n - 1}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
			t.Errorf("budget %d: %v", n-1, err)
		}
		if _, err := picsetgo.DecodeWithLimits(b, picsetgo.DecodeLimits{MaxDecodedBytes: n}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSimpleLosslessPayload(t *testing.T) {
	data := mustDecodeBase64(t, staticAlphaWebPBase64)
	if p := simpleLossless(data); len(p) != 19 || !bytes.Equal(p, data[20:39]) {
		t.Fatalf("odd-size VP8L payload includes padding or header: %x", p)
	}
	for _, input := range [][]byte{data[:39], append(bytes.Clone(data), 0), mustDecodeBase64(t, extendedVP8XBase64), mustDecodeBase64(t, lossyVP8Base64)} {
		if simpleLossless(input) != nil {
			t.Fatal("bypassed RIFF parser")
		}
	}
	bad := bytes.Clone(data)
	copy(bad[16:20], []byte{255, 255, 255, 255})
	if simpleLossless(bad) != nil {
		t.Fatal("accepted oversized chunk")
	}
	if _, err := picsetgo.DecodeWithLimits(data, picsetgo.DecodeLimits{MaxWidth: 1}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
		t.Fatalf("limit: %v", err)
	}
}
