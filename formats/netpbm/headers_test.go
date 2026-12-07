package netpbm

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"
)

func netpbmHeaderFixture(kind int, width, height, maxval string) []byte {
	header := fmt.Sprintf("P%d\n%s %s\n", kind, width, height)
	if kind != 1 && kind != 4 {
		header += maxval + "\n"
	}
	switch kind {
	case 1, 2:
		return []byte(header + "0\n")
	case 3:
		return []byte(header + "0 0 0\n")
	case 4, 5:
		return append([]byte(header), 0)
	default:
		return append([]byte(header), 0, 0, 0)
	}
}

func TestNetPBMRejectsMalformedHeaderNumbers(t *testing.T) {
	for kind := 1; kind <= 6; kind++ {
		for _, tc := range []struct{ name, width, height, maxval string }{
			{"width suffix", "1x", "1", "255"},
			{"height suffix", "1", "1x", "255"},
			{"fractional height", "1", "1.5", "255"},
			{"height overflow", "1", "999999999999999999999999", "255"},
		} {
			t.Run(fmt.Sprintf("P%d/%s", kind, tc.name), func(t *testing.T) {
				img, err := (Decoder{}).Decode(netpbmHeaderFixture(kind, tc.width, tc.height, tc.maxval))
				if err == nil || img != nil {
					t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
				}
			})
		}
		if kind == 1 || kind == 4 {
			continue
		}
		for _, maxval := range []string{"255x", "255.5", "999999999999999999999999"} {
			t.Run(fmt.Sprintf("P%d/maxval=%s", kind, maxval), func(t *testing.T) {
				img, err := (Decoder{}).Decode(netpbmHeaderFixture(kind, "1", "1", maxval))
				if err == nil || img != nil {
					t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
				}
			})
		}
	}
}

func TestPAMRejectsMalformedHeaderNumbers(t *testing.T) {
	valid := "P7\nWIDTH 1\nHEIGHT 1\nDEPTH 3\nMAXVAL 255\nENDHDR\n"
	for _, field := range []string{"WIDTH 1", "HEIGHT 1", "DEPTH 3", "MAXVAL 255"} {
		for _, suffix := range []string{"x", ".5"} {
			t.Run(field+suffix, func(t *testing.T) {
				header := strings.Replace(valid, field+"\n", field+suffix+"\n", 1)
				img, err := (Decoder{}).Decode(append([]byte(header), 10, 20, 30))
				if err == nil || img != nil {
					t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
				}
			})
		}
	}
}

func TestPAMRejectsConflictingTupleTypes(t *testing.T) {
	for _, tc := range []struct {
		name, tupleType string
		depth           int
	}{
		{"RGB marked as RGBA", "RGB_ALPHA", 3},
		{"RGBA marked as RGB", "RGB", 4},
		{"grayscale marked as RGB", "RGB", 1},
		{"RGB marked as grayscale", "GRAYSCALE", 3},
		{"RGB marked as grayscale alpha", "GRAYSCALE_ALPHA", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			header := fmt.Sprintf("P7\nWIDTH 1\nHEIGHT 1\nDEPTH %d\nMAXVAL 255\nTUPLTYPE %s\nENDHDR\n", tc.depth, tc.tupleType)
			data := append([]byte(header), make([]byte, tc.depth)...)
			if img, err := (Decoder{}).Decode(data); err == nil || img != nil {
				t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
			}
		})
	}
}

func TestPAMRejectsDuplicateRequiredHeaders(t *testing.T) {
	valid := "P7\nWIDTH 1\nHEIGHT 1\nDEPTH 3\nMAXVAL 255\nTUPLTYPE RGB\nENDHDR\n"
	for _, field := range []string{"WIDTH 1", "HEIGHT 1", "DEPTH 3", "MAXVAL 255"} {
		t.Run(field, func(t *testing.T) {
			header := strings.Replace(valid, field+"\n", field+"\n"+field+"\n", 1)
			data := append([]byte(header), 10, 20, 30)
			if img, err := (Decoder{}).Decode(data); err == nil || img != nil {
				t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
			}
			var sampleErr *SampleError
			if _, err := InspectSamples(data); !errors.As(err, &sampleErr) || sampleErr.Code != "INVALID_FILE" {
				t.Fatalf("InspectSamples error = %v, want INVALID_FILE", err)
			}
		})
	}
}

func TestNetPBMConfigLimitsExpandedRaster(t *testing.T) {
	header := "P7\nWIDTH 70000000\nHEIGHT 1\nDEPTH 2\nMAXVAL 65535\nTUPLTYPE GRAYSCALE_ALPHA\nENDHDR\n"
	if _, err := DecodeConfig(strings.NewReader(header)); err == nil || !strings.Contains(err.Error(), "byte count") {
		t.Fatalf("DecodeConfig error = %v, want expanded raster byte limit", err)
	}
}

func TestInspectSamplesReturnsTypedHeaderErrors(t *testing.T) {
	for _, data := range []string{"P5\ninvalid 1\n255\n", "P7\nWIDTH invalid\nHEIGHT 1\nDEPTH 1\nMAXVAL 255\nTUPLTYPE GRAYSCALE\nENDHDR\n", "P7\nWIDTH 1\n"} {
		_, err := InspectSamples([]byte(data))
		if sampleErr, ok := err.(*SampleError); !ok || sampleErr.Code != "INVALID_FILE" {
			t.Errorf("InspectSamples(%q) error = %T %v, want *SampleError with code INVALID_FILE", data, err, err)
		}
	}
}

func TestPAMBlackAndWhiteRequiresMaxvalOne(t *testing.T) {
	header := "P7\nWIDTH 1\nHEIGHT 1\nDEPTH 1\nMAXVAL 255\nTUPLTYPE BLACKANDWHITE\nENDHDR\n"
	if img, err := (Decoder{}).Decode(append([]byte(header), 1)); err == nil || img != nil {
		t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
	}
}

func TestPAMHeaderOrderCommentsAndBinarySamples(t *testing.T) {
	data := []byte("P7\n# reordered header\nMAXVAL 255\n\nDEPTH 3\nHEIGHT 2\nWIDTH 1\nENDHDR\n")
	data = append(data, 10, 32, 35, 0, 128, 255)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 1, 2) {
		t.Fatalf("bounds=%v", img.Bounds())
	}
	if img.Meta["tupltype"] != "RGB" {
		t.Fatalf("metadata=%v", img.Meta)
	}
	for y, want := range []color.NRGBA{{10, 32, 35, 255}, {0, 128, 255, 255}} {
		if got := color.NRGBAModel.Convert(img.Image.At(0, y)); got != want {
			t.Errorf("pixel(0,%d)=%v, want %v", y, got, want)
		}
	}
}
