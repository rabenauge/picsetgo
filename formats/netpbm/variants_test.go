package netpbm

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestNetPBMImportAdditionalVariants(t *testing.T) {
	for _, tc := range []struct {
		name, format string
		data         []byte
		width        int
		model        color.Model
		pixel        color.Color
	}{
		{"raw16.pgm", "pgm", nil, 3, color.Gray16Model, color.Gray16{Y: 0x1234}},
		{"raw16.ppm", "ppm", []byte("P6\n2 1\n1023\n\x00\x00\x00\x00\x00\x00\x00\x01\x02\x00\x03\xff"), 2, color.RGBA64Model, color.RGBA64{R: 64, G: 32799, B: 65535, A: 65535}},
		{"full-range.ppm", "ppm", []byte("P6\n2 1\n65535\n\xff\x00\x00\x01\x02\x03\x12\x34\x56\x78\x9a\xbc"), 2, color.RGBA64Model, color.RGBA64{R: 0x1234, G: 0x5678, B: 0x9abc, A: 0xffff}},
		{"grayscale_alpha.pam", "pam", nil, 2, color.NRGBA64Model, color.NRGBA64{R: 65535, G: 65535, B: 65535}},
		{"blackandwhite_alpha.pam", "pam", nil, 2, color.NRGBAModel, color.NRGBA{R: 255, G: 255, B: 255}},
		{"gray-le.pfm", "pfm", nil, 1, color.NRGBAModel, nil},
		{"rgb-be.pfm", "pfm", nil, 1, color.NRGBAModel, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := tc.data
			if data == nil {
				var err error
				data, err = os.ReadFile("../../testimgs/netpbm/" + tc.name)
				if err != nil {
					t.Fatal(err)
				}
			}
			result, err := picsetgo.DecodeReader(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if result.Format != tc.format || result.ColorModel() != tc.model || result.Bounds().Dx() != tc.width {
				t.Fatalf("format=%s model=%v bounds=%v", result.Format, result.ColorModel(), result.Bounds())
			}
			if tc.pixel != nil && result.At(1, 0) != tc.pixel {
				t.Fatalf("pixel=%v, want %v", result.At(1, 0), tc.pixel)
			}
			if tc.name == "gray-le.pfm" {
				// The source stores black on the bottom row and linear 1 on top.
				// Reinhard maps linear 1 to 0.5, which encodes to 188 in sRGB.
				if result.At(0, 0) != (color.NRGBA{R: 188, G: 188, B: 188, A: 255}) || result.At(0, 1) != (color.NRGBA{A: 255}) {
					t.Fatalf("PFM pixels=%v, %v", result.At(0, 0), result.At(0, 1))
				}
			}
			cfg, err := DecodeConfig(bytes.NewReader(data))
			if err != nil || cfg.Width != tc.width || cfg.Height != result.Bounds().Dy() || cfg.ColorModel != tc.model {
				t.Fatalf("DecodeConfig = %+v, %v", cfg, err)
			}
		})
	}
}

func TestNetPBMConfigWithoutAdditionalVariantRasters(t *testing.T) {
	for _, header := range []string{"P5\n1 1\n65535\n", "P6\n1 1\n1023\n", "P7\nWIDTH 1\nHEIGHT 1\nDEPTH 2\nMAXVAL 255\nTUPLTYPE GRAYSCALE_ALPHA\nENDHDR\n", "Pf\n1 1\n-1\n", "Pf\n1 1\n-" + strings.Repeat("0", 70) + "1\n"} {
		cfg, err := DecodeConfig(bytes.NewBufferString(header))
		if err != nil || cfg.Width != 1 || cfg.Height != 1 {
			t.Errorf("DecodeConfig(%q) = %+v, %v", header, cfg, err)
		}
	}
}

func TestNetPBMVariantsHaveExpectedPixels(t *testing.T) {
	for _, tc := range []struct {
		name          string
		data          []byte
		width, height int
		want          []color.NRGBA
	}{
		{"P2 scaling and comments", []byte("P2\n# dimensions\n3 1\n15\n0 # black\n7 15\n"), 3, 1, []color.NRGBA{{A: 255}, {119, 119, 119, 255}, {255, 255, 255, 255}}},
		{"P2 decimal sample with leading zeros", []byte("P2\n1 1\n255\n" + strings.Repeat("0", 70) + "127\n"), 1, 1, []color.NRGBA{{127, 127, 127, 255}}},
		{"P3 scaling", []byte("P3\n2 1\n15\n15 0 0 0 15 7\n"), 2, 1, []color.NRGBA{{R: 255, A: 255}, {G: 255, B: 119, A: 255}}},
		{"P4 bit order and row padding", append([]byte("P4\n9 2\n"), 0x80, 0x80, 0x40, 0x7f), 9, 2, []color.NRGBA{{A: 255}, {255, 255, 255, 255}, {255, 255, 255, 255}, {255, 255, 255, 255}, {255, 255, 255, 255}, {255, 255, 255, 255}, {255, 255, 255, 255}, {255, 255, 255, 255}, {A: 255}, {255, 255, 255, 255}, {A: 255}, {255, 255, 255, 255}, {255, 255, 255, 255}, {255, 255, 255, 255}, {255, 255, 255, 255}, {255, 255, 255, 255}, {255, 255, 255, 255}, {255, 255, 255, 255}}},
		{"P5 binary whitespace is data", append([]byte("P5\n3 1\n255\n"), 10, 32, 35), 3, 1, []color.NRGBA{{10, 10, 10, 255}, {32, 32, 32, 255}, {35, 35, 35, 255}}},
		{"P5 single CR separator before LF sample and trailing byte", []byte("P5\n1 1\n255\r\n\xff"), 1, 1, []color.NRGBA{{10, 10, 10, 255}}},
		{"P6 binary whitespace is data", append([]byte("P6\n1 1\n255\n"), 10, 32, 35), 1, 1, []color.NRGBA{{10, 32, 35, 255}}},
		{"PAM 16 bit grayscale", append([]byte("P7\nWIDTH 2\nHEIGHT 1\nDEPTH 1\nMAXVAL 65535\nTUPLTYPE GRAYSCALE\nENDHDR\n"), 0x80, 0, 0xff, 0xff), 2, 1, []color.NRGBA{{127, 127, 127, 255}, {255, 255, 255, 255}}},
		{"PAM 16 bit RGB", append([]byte("P7\nWIDTH 1\nHEIGHT 1\nDEPTH 3\nMAXVAL 1023\nTUPLTYPE RGB\nENDHDR\n"), 3, 255, 2, 0, 0, 0), 1, 1, []color.NRGBA{{255, 127, 0, 255}}},
		{"PAM alpha", append([]byte("P7\nWIDTH 2\nHEIGHT 1\nDEPTH 4\nMAXVAL 255\nTUPLTYPE RGB_ALPHA\nENDHDR\n"), 123, 45, 67, 128, 12, 34, 56, 0), 2, 1, []color.NRGBA{{123, 45, 67, 128}, {12, 34, 56, 0}}},
		{"PAM 16 bit alpha", append([]byte("P7\nWIDTH 1\nHEIGHT 1\nDEPTH 4\nMAXVAL 65535\nENDHDR\n"), 0xff, 0xff, 0x80, 0, 0, 0, 0x80, 0), 1, 1, []color.NRGBA{{255, 127, 0, 127}}},
		{"PAM black and white", append([]byte("P7\nWIDTH 2\nHEIGHT 1\nDEPTH 1\nMAXVAL 1\nTUPLTYPE BLACKANDWHITE\nENDHDR\n"), 0, 1), 2, 1, []color.NRGBA{{A: 255}, {255, 255, 255, 255}}},
		{"PPM inline header", append([]byte("P6 1 1 255\n"), 12, 34, 56), 1, 1, []color.NRGBA{{12, 34, 56, 255}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			decoded, err := (Decoder{}).Decode(tc.data)
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Bounds() != image.Rect(0, 0, tc.width, tc.height) {
				t.Fatalf("bounds=%v", decoded.Bounds())
			}
			encoded, err := picsetgo.EncodePNG(decoded)
			if err != nil {
				t.Fatal(err)
			}
			roundtrip, err := png.Decode(bytes.NewReader(encoded))
			if err != nil {
				t.Fatal(err)
			}
			for i, want := range tc.want {
				for stage, img := range map[string]image.Image{"decoded": decoded.Image, "PNG": roundtrip} {
					if got := color.NRGBAModel.Convert(img.At(i%tc.width, i/tc.width)); got != want {
						t.Fatalf("%s pixel%d=%v want %v", stage, i, got, want)
					}
				}
			}
		})
	}
}

func TestNetPBMRejectsInvalidSamples(t *testing.T) {
	for name, data := range map[string][]byte{
		"invalid PBM token":         []byte("P1\n1 1\n2\n"),
		"negative PGM sample":       []byte("P2\n1 1\n255\n-1\n"),
		"PGM exceeds maxval":        []byte("P2\n1 1\n15\n16\n"),
		"invalid PPM number":        []byte("P3\n1 1\n255\nred 0 0\n"),
		"PPM exceeds maxval":        []byte("P3\n1 1\n15\n16 0 0\n"),
		"binary PGM exceeds maxval": append([]byte("P5\n1 1\n15\n"), 16),
		"binary PPM exceeds maxval": append([]byte("P6\n1 1\n15\n"), 16, 0, 0),
		"16-bit PGM exceeds maxval": append([]byte("P5\n1 1\n256\n"), 1, 1),
		"16-bit PPM truncated":      append([]byte("P6\n1 1\n1023\n"), 0, 0, 0, 0, 0),
		"PAM exceeds maxval":        append([]byte("P7\nWIDTH 1\nHEIGHT 1\nDEPTH 3\nMAXVAL 15\nENDHDR\n"), 16, 0, 0),
		"PAM missing height":        []byte("P7\nWIDTH 1\nDEPTH 3\nMAXVAL 255\nENDHDR\n"),
		"PAM truncated sample":      append([]byte("P7\nWIDTH 1\nHEIGHT 1\nDEPTH 3\nMAXVAL 65535\nENDHDR\n"), 0, 0, 0, 0, 0),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := (Decoder{}).Decode(data); err == nil {
				t.Fatal("accepted invalid NetPBM")
			}
		})
	}
}
