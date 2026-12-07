package tiff_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/tiff"
	stdtiff "golang.org/x/image/tiff"
)

func TestTIFFExportRegistration(t *testing.T) {
	for _, suffix := range []string{".tif", ".tiff"} {
		info, err := picsetgo.ExportFormatByExtension(suffix)
		if err != nil {
			t.Fatal(err)
		}
		if info.Format != "tiff" || info.SupportsAnimation || !info.SupportsTransparency || !info.SupportsPartialAlpha || info.MaxBitDepth != 16 {
			t.Fatalf("export info for %s = %+v", suffix, info)
		}
	}
	img := &picsetgo.Image{Image: image.NewGray(image.Rect(0, 0, 1, 1))}
	url, err := picsetgo.EncodeDataURLAs(img, "tiff", nil)
	if err != nil || !strings.HasPrefix(url, "data:image/tiff;base64,") {
		t.Fatalf("TIFF data URL = %q, %v", url, err)
	}
}

func TestTIFFExportPreservesStraightColor(t *testing.T) {
	parent := image.NewNRGBA(image.Rect(-4, 3, 2, 6))
	parent.SetNRGBA(-2, 4, color.NRGBA{R: 213, G: 57, B: 9, A: 1})
	parent.SetNRGBA(-1, 5, color.NRGBA{R: 40, G: 60, B: 80})
	crop := parent.SubImage(image.Rect(-2, 4, 0, 6))
	deep := image.NewNRGBA64(image.Rect(5, -4, 9, -1))
	deep.SetNRGBA64(6, -3, color.NRGBA64{R: 0x1234, G: 0x5678, B: 0x9abc, A: 1})
	deep.SetNRGBA64(7, -2, color.NRGBA64{R: 0xabcd, G: 0x4321, B: 0x2345})
	deepCrop := deep.SubImage(image.Rect(6, -3, 8, -1))
	palette := image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{
		color.NRGBA{R: 213, G: 57, B: 9, A: 1},
		color.NRGBA{R: 40, G: 60, B: 80},
	})
	palette.SetColorIndex(1, 1, 1)
	for _, tc := range []struct {
		name        string
		source      image.Image
		first, last color.Color
	}{
		{"strided 8-bit crop", crop, color.NRGBA{R: 213, G: 57, B: 9, A: 1}, color.NRGBA{R: 40, G: 60, B: 80}},
		{"wrapped 8-bit image", struct{ image.Image }{crop}, color.NRGBA{R: 213, G: 57, B: 9, A: 1}, color.NRGBA{R: 40, G: 60, B: 80}},
		{"strided 16-bit crop", deepCrop, color.NRGBA64{R: 0x1234, G: 0x5678, B: 0x9abc, A: 1}, color.NRGBA64{R: 0xabcd, G: 0x4321, B: 0x2345}},
		{"wrapped 16-bit image", struct{ image.Image }{deepCrop}, color.NRGBA64{R: 0x1234, G: 0x5678, B: 0x9abc, A: 1}, color.NRGBA64{R: 0xabcd, G: 0x4321, B: 0x2345}},
		{"translucent palette", palette, color.NRGBA{R: 213, G: 57, B: 9, A: 1}, color.NRGBA{R: 40, G: 60, B: 80}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: tc.source}, "tiff", nil)
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := stdtiff.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if got, want := decoded.Bounds(), image.Rect(0, 0, 2, 2); got != want {
				t.Fatalf("decoded bounds = %v, want %v", got, want)
			}
			if a, b := decoded.At(0, 0), decoded.At(1, 1); a != tc.first || b != tc.last {
				t.Fatalf("decoded pixels = %v and %v, want %v and %v", a, b, tc.first, tc.last)
			}
		})
	}
}

func TestTIFFExportPreservesOpaque16BitPalette(t *testing.T) {
	want := color.RGBA64{R: 0x1234, G: 0x5678, B: 0x9abc, A: 0xffff}
	src := image.NewPaletted(image.Rect(0, 0, 4, 2), color.Palette{color.Black, want})
	src.SetColorIndex(2, 1, 1)
	var encoded bytes.Buffer
	if err := tiff.Encode(&encoded, src.SubImage(image.Rect(2, 1, 3, 2))); err != nil {
		t.Fatal(err)
	}
	decoded, err := stdtiff.Decode(&encoded)
	if err != nil {
		t.Fatal(err)
	}
	indexed, ok := decoded.(*image.Paletted)
	if !ok {
		t.Fatalf("decoded TIFF = %T, want indexed TIFF", decoded)
	}
	if got := indexed.At(0, 0); got != want {
		t.Fatalf("decoded palette entry = %v, want %v", got, want)
	}
}

func TestTIFFExportPreservesAssociated16BitColor(t *testing.T) {
	src := image.NewRGBA64(image.Rect(4, -1, 5, 0))
	want := color.RGBA64{R: 0x0123, G: 0x0456, B: 0x0789, A: 0x8001}
	src.SetRGBA64(4, -1, want)
	var encoded bytes.Buffer
	if err := tiff.Encode(&encoded, struct{ image.Image }{src}); err != nil {
		t.Fatal(err)
	}
	decoded, err := stdtiff.Decode(&encoded)
	if err != nil {
		t.Fatal(err)
	}
	if got := decoded.At(0, 0); got != want {
		t.Fatalf("decoded pixel = %v, want %v", got, want)
	}
}

func TestTIFFExportCompression(t *testing.T) {
	src := &picsetgo.Image{Image: image.NewGray(image.Rect(0, 0, 20, 20))}
	for _, tc := range []struct {
		name string
		opts *picsetgo.EncodeOptions
		want uint16
	}{
		{"default Deflate", nil, 8},
		{"uncompressed", &picsetgo.EncodeOptions{FormatOptions: &tiff.EncodeOptions{Uncompressed: true}}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := picsetgo.EncodeBytes(src, "tiff", tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			ifd := data[binary.LittleEndian.Uint32(data[4:8]):]
			for i := 0; i < int(binary.LittleEndian.Uint16(ifd)); i++ {
				entry := ifd[2+12*i:]
				if binary.LittleEndian.Uint16(entry) == 259 { // Compression tag.
					if got := binary.LittleEndian.Uint16(entry[8:]); got != tc.want {
						t.Fatalf("TIFF compression tag = %d, want %d", got, tc.want)
					}
					return
				}
			}
			t.Fatal("TIFF compression tag missing")
		})
	}
}

type shortTIFFWriter struct{}

func (shortTIFFWriter) Write([]byte) (int, error) { return 0, nil }

func TestTIFFExportRejectsShortWrites(t *testing.T) {
	if err := tiff.Encode(shortTIFFWriter{}, image.NewGray(image.Rect(0, 0, 1, 1))); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short write error = %v, want %v", err, io.ErrShortWrite)
	}
}

func TestTIFFExportRejectsInvalidOptionsAndDimensions(t *testing.T) {
	img := &picsetgo.Image{Image: image.NewGray(image.Rect(0, 0, 1, 1))}
	var buf bytes.Buffer
	if err := picsetgo.Encode(&buf, img, "tiff", &picsetgo.EncodeOptions{FormatOptions: true}); !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) || buf.Len() != 0 {
		t.Fatalf("invalid options returned %v and wrote %d bytes", err, buf.Len())
	}
	if err := tiff.Encode(&buf, image.NewGray(image.Rect(0, 0, 65536, 1))); err == nil || buf.Len() != 0 {
		t.Fatalf("out-of-range dimensions returned %v and wrote %d bytes", err, buf.Len())
	}
}
