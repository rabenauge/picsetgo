package avif_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
)

func fixture(t *testing.T, name, format string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "internal", "heif", "testdata", name+"."+format))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestAVIFPremultipliedAlpha(t *testing.T) {
	const format = "avif"
	t.Run(format, func(t *testing.T) {
		decoded, err := picsetgo.Decode(fixture(t, "premultiplied", format))
		if err != nil {
			t.Fatal(err)
		}
		for x, want := range []color.NRGBA{{80, 120, 160, 255}, {79, 119, 159, 128}, {0, 0, 0, 0}} {
			if got := color.NRGBAModel.Convert(decoded.Image.At(x, 0)); got != want {
				t.Fatalf("pixel %d=%v, want %v", x, got, want)
			}
		}
	})
}

func TestAVIFLimitsCodedDimensionsBeforeDecoding(t *testing.T) {
	const format = "avif"
	data := fixture(t, "opaque", format)
	offset := bytes.Index(data, []byte("ispe"))
	if offset < 0 || offset+16 > len(data) {
		t.Fatal("fixture lacks ispe dimensions")
	}
	// Reject excessive coded dimensions before decoding the bitstream.
	binary.BigEndian.PutUint32(data[offset+8:offset+12], 10001)
	binary.BigEndian.PutUint32(data[offset+12:offset+16], 10001)
	decoded, err := picsetgo.Decode(data)
	if decoded != nil || err == nil || !strings.Contains(strings.ToLower(err.Error()), "limit") {
		t.Fatalf("%s oversized coded image=(%v,%v), want limit error", format, decoded, err)
	}
}

func TestAVIFLimitsOutputBytesBeforeDecoding(t *testing.T) {
	const format = "avif"
	data := fixture(t, "opaque", format)
	offset := bytes.Index(data, []byte("ispe"))
	if offset < 0 || offset+16 > len(data) {
		t.Fatal("fixture lacks ispe dimensions")
	}
	// Reject excessive coded dimensions before decoding the bitstream.
	binary.BigEndian.PutUint32(data[offset+8:offset+12], 8193)
	binary.BigEndian.PutUint32(data[offset+12:offset+16], 8193)
	decoded, err := picsetgo.Decode(data)
	if decoded != nil || err == nil || !strings.Contains(strings.ToLower(err.Error()), "limit") {
		t.Fatalf("%s oversized coded image=(%v,%v), want limit error", format, decoded, err)
	}
}

// Distinct literal RGB values catch channel swapping and incorrect conversion;
// odd width and two rows catch incorrect row handling.
func TestAVIFPixelsAndPNG(t *testing.T) {
	const format = "avif"
	for _, name := range []string{"opaque", "alpha", "rotated"} {
		t.Run(format+"/"+name, func(t *testing.T) {
			data := fixture(t, name, format)
			original := bytes.Clone(data)
			decoded, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			bounds := image.Rect(0, 0, 3, 2)
			if name == "rotated" {
				bounds = image.Rect(0, 0, 2, 3)
			}
			if decoded.Format != format || decoded.Bounds() != bounds || len(decoded.Frames) != 0 {
				t.Fatalf("decoded format=%s bounds=%v frames=%d", decoded.Format, decoded.Bounds(), len(decoded.Frames))
			}
			if decoded.Meta["width"] != bounds.Dx() || decoded.Meta["height"] != bounds.Dy() {
				t.Fatalf("metadata=%v", decoded.Meta)
			}
			encoded, err := picsetgo.EncodePNG(decoded)
			if err != nil {
				t.Fatal(err)
			}
			output, err := png.Decode(bytes.NewReader(encoded))
			if err != nil {
				t.Fatal(err)
			}
			for y := 0; y < bounds.Dy(); y++ {
				for x := 0; x < bounds.Dx(); x++ {
					alpha := uint8(255)
					if name == "alpha" {
						alpha = []uint8{255, 128, 0}[x]
					} else if name == "rotated" {
						alpha = []uint8{255, 128, 0}[y]
					}
					want := color.NRGBA{R: 80, G: 120, B: 160, A: alpha}
					for _, img := range []image.Image{decoded.Image, output} {
						got := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
						if got != want {
							t.Fatalf("pixel (%d,%d)=%v, want %v", x, y, got, want)
						}
					}
				}
			}
			if !bytes.Equal(data, original) {
				t.Fatal("decoder modified the input")
			}
		})
	}
}

func TestAVIFTruncatedContainers(t *testing.T) {
	const format = "avif"
	data := fixture(t, "alpha", format)
	for _, length := range []int{12, 24, len(data) / 2} {
		t.Run(fmt.Sprintf("%s/prefix=%d", format, length), func(t *testing.T) {
			decoded, err := picsetgo.Decode(data[:length])
			var typed *picsetgo.DecodeError
			if decoded != nil || !errors.As(err, &typed) || typed.Format != format {
				t.Fatalf("Decode=(%v,%v), want recognized %s error", decoded, err, format)
			}
		})
	}
}

func TestAVIFConcurrentDecoding(t *testing.T) {
	inputs := [][]byte{fixture(t, "opaque", "avif"), fixture(t, "alpha", "avif")}
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Go(func() {
			for iteration := 0; iteration < 4; iteration++ {
				decoded, err := picsetgo.Decode(inputs[iteration%2])
				if err != nil {
					t.Error(err)
					return
				}
				if got := color.NRGBAModel.Convert(decoded.Image.At(0, 0)); got != (color.NRGBA{R: 80, G: 120, B: 160, A: 255}) {
					t.Errorf("pixel=%v", got)
				}
			}
		})
	}
	wg.Wait()
}

func TestPublicRasterLimits(t *testing.T) {
	data := fixture(t, "opaque", "avif")
	for _, limits := range []picsetgo.DecodeLimits{{MaxWidth: 1}, {MaxPixels: 1}, {MaxDecodedBytes: 1}} {
		if _, err := picsetgo.DecodeWithLimits(data, limits); !errors.Is(err, picsetgo.ErrDecodeLimit) {
			t.Fatalf("limits %+v: %v", limits, err)
		}
	}
}
