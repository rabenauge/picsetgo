package icns

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"os"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestDecodeSelectsLargestReadableRendition(t *testing.T) {
	want := color.NRGBA{R: 230, G: 39, B: 146, A: 98}
	large := pngRendition(t, 512, want)
	input := iconFile(
		testElement{"ic08", pngRendition(t, 256, color.NRGBA{B: 90, A: 255})},
		testElement{"ic10", pngRendition(t, 1024, want)[:33]},
		testElement{"ic14", large},
		testElement{"TOC ", []byte("ignored")},
	)
	img, err := picsetgo.DecodeBySignature(input)
	if err != nil || img == nil {
		t.Fatalf("DecodeBySignature = %v, %v", img, err)
	}
	if img.Format != "icns" || img.Bounds() != image.Rect(0, 0, 512, 512) || img.At(0, 0) != want {
		t.Fatalf("format=%s, bounds=%v, pixel=%v", img.Format, img.Bounds(), img.At(0, 0))
	}
}

func TestDecodeLegacyRenditions(t *testing.T) {
	mask := append([]byte{73}, bytes.Repeat([]byte{255}, 255)...)
	rgb := []byte{255, 41, 251, 41, 255, 64, 251, 64, 255, 170, 251, 170}
	interleaved := bytes.Repeat([]byte{99, 41, 64, 170}, 256)
	argb := append([]byte("ARGB\xff\x49\xfb\x49"), rgb...)
	mono := make([]byte, 64)
	mono[0], mono[32] = 0xc0, 0x80
	indexed4 := append([]byte{0x73}, make([]byte, 127)...)
	indexed8 := append([]byte{225, 245}, make([]byte, 254)...)
	for _, tt := range []struct {
		name  string
		input []byte
		want  color.NRGBA
	}{
		{"RLE RGB and separate mask", iconFile(testElement{"s8mk", mask}, testElement{"is32", rgb}), color.NRGBA{R: 41, G: 64, B: 170, A: 73}},
		{"uncompressed xRGB and separate mask", iconFile(testElement{"is32", interleaved}, testElement{"s8mk", mask}), color.NRGBA{R: 41, G: 64, B: 170, A: 73}},
		{"ARGB has its own alpha", iconFile(testElement{"ic04", argb}, testElement{"s8mk", bytes.Repeat([]byte{255}, 256)}), color.NRGBA{R: 41, G: 64, B: 170, A: 73}},
		{"one bit image and mask", iconFile(testElement{"ics#", mono}), color.NRGBA{A: 255}},
		{"four bit image uses mono mask", iconFile(testElement{"ics4", indexed4}, testElement{"ics#", mono}), color.NRGBA{R: 2, G: 171, B: 234, A: 255}},
		{"eight bit image uses same-size alpha", iconFile(testElement{"ics8", indexed8}, testElement{"s8mk", mask}, testElement{"ics#", mono}), color.NRGBA{G: 238, A: 73}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			img, err := picsetgo.Decode(tt.input)
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds() != image.Rect(0, 0, 16, 16) || img.At(0, 0) != tt.want {
				t.Fatalf("bounds=%v pixel=%v want %v", img.Bounds(), img.At(0, 0), tt.want)
			}
		})
	}
}

func TestDecodeEmbeddedJPEG2000PreservesStraightAlpha(t *testing.T) {
	jp2, err := os.ReadFile("../../testimgs/jpeg2000/rgba.jp2")
	if err != nil {
		t.Fatal(err)
	}
	img, err := picsetgo.Decode(iconFile(testElement{"ic08", jp2}))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 16, 8) {
		t.Fatalf("bounds = %v", img.Bounds())
	}
	if got, want := img.At(3, 5), (color.NRGBA{R: 39, G: 85, B: 56, A: 53}); got != want {
		t.Fatalf("pixel = %v, want %v", got, want)
	}
}

func TestDecodeRejectsMalformedContainers(t *testing.T) {
	for _, tt := range []struct {
		name string
		data []byte
	}{
		{"missing length", []byte("icns")},
		{"short file length", []byte("icns\x00\x00\x00\x07")},
		{"long file length", []byte("icns\xff\xff\xff\xff")},
		{"short element header", []byte("icns\x00\x00\x00\x0bic0")},
		{"zero element length", []byte("icns\x00\x00\x00\x10ic10\x00\x00\x00\x00")},
		{"overlong element", []byte("icns\x00\x00\x00\x10ic10\xff\xff\xff\xff")},
		{"unknown element only", iconFile(testElement{"TOC ", nil})},
		{"RLE ends inside plane", iconFile(testElement{"ic04", []byte("ARGB\xff\xff")})},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := picsetgo.Decode(tt.data)
			var decodeErr *picsetgo.DecodeError
			if !errors.As(err, &decodeErr) || decodeErr.Format != "icns" {
				t.Fatalf("error = %v, want recognized ICNS decoding error", err)
			}
		})
	}
}

func TestEncodeAppleIconSizesAndTransparentPadding(t *testing.T) {
	want := color.NRGBA{R: 111, G: 55, B: 203, A: 109}
	src := image.NewNRGBA(image.Rect(7, 10, 15, 14))
	draw.Draw(src, src.Bounds(), image.NewUniform(want), image.Point{}, draw.Src)
	data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, "icns", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 8 || string(data[:4]) != "icns" || int(binary.BigEndian.Uint32(data[4:8])) != len(data) {
		t.Fatal("bad ICNS header")
	}
	wantSizes := map[string]int{"ic04": 16, "ic05": 32, "ic07": 128, "ic08": 256, "ic09": 512, "ic10": 1024, "ic11": 32, "ic12": 64, "ic13": 256, "ic14": 512}
	for offset := 8; offset < len(data); {
		if len(data)-offset < 8 {
			t.Fatal("incomplete element header")
		}
		kind := string(data[offset : offset+4])
		size := int(binary.BigEndian.Uint32(data[offset+4 : offset+8]))
		if size < 8 || size > len(data)-offset {
			t.Fatalf("bad %s element size %d", kind, size)
		}
		pixels := wantSizes[kind]
		if pixels == 0 {
			t.Fatalf("unexpected or duplicate element %q", kind)
		}
		delete(wantSizes, kind)
		payload := data[offset+8 : offset+size]
		var img image.Image
		if kind == "ic04" || kind == "ic05" {
			if !bytes.HasPrefix(payload, []byte("ARGB")) {
				t.Fatalf("%s lacks ARGB signature", kind)
			}
			img, err = picsetgo.Decode(iconFile(testElement{kind, payload}))
		} else {
			img, err = png.Decode(bytes.NewReader(payload))
		}
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if img.Bounds() != image.Rect(0, 0, pixels, pixels) {
			t.Fatalf("%s bounds = %v", kind, img.Bounds())
		}
		if got := img.At(pixels/2, pixels/2); got != want {
			t.Fatalf("%s center = %v, want %v", kind, got, want)
		}
		_, _, _, paddingAlpha := img.At(pixels/2, pixels/4-1).RGBA()
		_, _, _, edgeAlpha := img.At(0, pixels/4).RGBA()
		if paddingAlpha != 0 || edgeAlpha != 109*257 {
			t.Fatalf("%s padding alpha = %d, edge alpha = %d", kind, paddingAlpha, edgeAlpha)
		}
		offset += size
	}
	if len(wantSizes) > 0 {
		t.Fatalf("missing %v", wantSizes)
	}
}

func TestEncodeRejectsOptionsEmptyImageAndShortWrites(t *testing.T) {
	img := &picsetgo.Image{Image: image.NewNRGBA(image.Rect(0, 0, 1, 1))}
	if err := picsetgo.Encode(io.Discard, img, "icns", &picsetgo.EncodeOptions{FormatOptions: struct{}{}}); !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) {
		t.Fatalf("invalid options error = %v", err)
	}
	if err := picsetgo.Encode(io.Discard, &picsetgo.Image{Image: image.NewNRGBA(image.Rectangle{})}, "icns", nil); err == nil {
		t.Fatal("empty image accepted")
	}
	if err := picsetgo.Encode(shortWriter{}, img, "icns", nil); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short write error = %v", err)
	}
}

type shortWriter struct{}

func (shortWriter) Write(data []byte) (int, error) { return len(data) - 1, nil }

type testElement struct {
	kind string
	data []byte
}

func iconFile(chunks ...testElement) []byte {
	b := []byte("icns\x00\x00\x00\x00")
	for _, chunk := range chunks {
		b = append(b, chunk.kind...)
		b = binary.BigEndian.AppendUint32(b, uint32(len(chunk.data)+8))
		b = append(b, chunk.data...)
	}
	binary.BigEndian.PutUint32(b[4:8], uint32(len(b)))
	return b
}

func pngRendition(t *testing.T, size int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestDirectReaderAndConfigAgreeAfterRenditionFallback(t *testing.T) {
	small := pngRendition(t, 16, color.NRGBA{G: 50, A: 200})
	large := pngRendition(t, 32, color.NRGBA{R: 10, A: 100})
	input := iconFile(testElement{"icp4", small}, testElement{"ic11", large[:33]})
	cfg, err := DecodeConfig(bytes.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	pixels, err := Decode(bytes.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 16 || cfg.Height != 16 || cfg.ColorModel != pixels.ColorModel() || pixels.Bounds() != image.Rect(0, 0, 16, 16) {
		t.Fatalf("config = %+v, bounds = %v", cfg, pixels.Bounds())
	}
}

func TestICNSImportDoesNotRegisterStandaloneJPEG2000(t *testing.T) {
	for _, format := range []string{"jp2", "j2k"} {
		for _, registered := range picsetgo.RegisteredFormats() {
			if registered == format {
				t.Errorf("ICNS package registered the %s decoder", format)
			}
		}
		if _, err := picsetgo.ExportFormat(format); !errors.Is(err, picsetgo.ErrUnsupportedExportFormat) {
			t.Errorf("ICNS package registered the %s encoder", format)
		}
	}
}

func TestDecodeUncompressedIt32WithoutPrefix(t *testing.T) {
	const count = 128 * 128
	payload := bytes.Repeat([]byte{0, 23, 113, 207}, count)
	mask := bytes.Repeat([]byte{177}, count)
	input := iconFile(testElement{"it32", payload}, testElement{"t8mk", mask})
	img, err := Decode(bytes.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := img.At(127, 127), (color.NRGBA{R: 23, G: 113, B: 207, A: 177}); got != want {
		t.Fatalf("last pixel = %v, want %v", got, want)
	}
}

func TestCollectionRenditions(t *testing.T) {
	data := iconFile(testElement{"icp5", pngRendition(t, 32, color.NRGBA{A: 255})}, testElement{"icp4", pngRendition(t, 16, color.NRGBA{A: 255})})
	c, err := picsetgo.OpenCollectionBytes(data)
	if err != nil || c.Len() != 2 {
		t.Fatal(c, err)
	}
	p, err := c.Decode(1)
	if err != nil || p.Bounds().Dx() != 16 {
		t.Fatal(p, err)
	}
}
