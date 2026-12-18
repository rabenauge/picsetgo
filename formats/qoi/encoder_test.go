package qoi

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"io"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestQOIExport(t *testing.T) {
	info, err := picsetgo.ExportFormatByExtension(".qoi")
	if err != nil || info.Format != "qoi" || info.MimeTypes[0] != "image/x-qoi" ||
		info.SupportsAnimation || !info.SupportsTransparency || !info.SupportsPartialAlpha || info.MaxBitDepth != 8 {
		t.Fatalf("QOI descriptor: %+v, %v", info, err)
	}
	// RGBA, DIFF, LUMA, RUN, INDEX and RGB. The run crosses the row boundary.
	pixels := []color.NRGBA{
		{10, 20, 30, 128}, {11, 18, 30, 128}, {13, 23, 37, 128}, {13, 23, 37, 128},
		{13, 23, 37, 128}, {10, 20, 30, 128}, {200, 80, 90, 128}, {7, 9, 11, 0},
	}
	parent := image.NewNRGBA(image.Rect(-5, 1, 7, 6))
	src := parent.SubImage(image.Rect(-1, 2, 3, 4))
	for i, px := range pixels {
		parent.SetNRGBA(i%4-1, i/4+2, px)
	}
	got, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, "qoi", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := qoiFile(4, 2, 0xff, 10, 20, 30, 128, 0x72, 0xa5, 0x5a, 0xc1, 20,
		0xfe, 200, 80, 90, 0xff, 7, 9, 11, 0)
	if !bytes.Equal(got, want) {
		t.Fatalf("got %x, want %x", got, want)
	}
}

func TestQOIExportOpaqueRuns(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 25, 5))
	got, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, "qoi", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := qoiFile(25, 5, 0xfd, 0xfd, 0xc0)
	want[12] = 3
	if !bytes.Equal(got, want) {
		t.Fatalf("got %x, want %x", got, want)
	}
}

func TestQOIExportLinearRoundTrip(t *testing.T) {
	data := qoiFile(3, 1, 0x80, 0, 0xff, 1, 2, 3, 4, 0xff, 65, 2, 3, 4)
	data[13] = 1
	src, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	if buf.Bytes()[13] != 1 {
		t.Fatal("lost linear color space")
	}
	out, err := Decode(&buf)
	if err != nil {
		t.Fatal(err)
	}
	for x := range 3 {
		if out.At(x, 0) != src.At(x, 0) {
			t.Fatalf("linear pixel %d changed", x)
		}
	}
}

func TestEncodeStraightSamples(t *testing.T) {
	src := image.NewNRGBA64(image.Rect(0, 0, 129, 31))
	for y := range 31 {
		for x := range 129 {
			src.SetNRGBA64(x, y, color.NRGBA64{
				R: uint16(x) * 257, G: uint16(y) * 257, B: 0xabcd, A: uint16(x) * 512,
			})
		}
	}
	var b bytes.Buffer
	if err := Encode(&b, src); err != nil {
		t.Fatal(err)
	}
	out, err := Decode(&b)
	if err != nil {
		t.Fatal(err)
	}
	for y := range 31 {
		for x := range 129 {
			want := color.NRGBA{uint8(x), uint8(y), 0xab, uint8(2 * x)}
			if got := out.At(x, y); got != want {
				t.Fatalf("pixel (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
}

type shortWriter struct{}

func (shortWriter) Write(b []byte) (int, error) { return len(b) - 1, nil }

func TestQOIExportErrors(t *testing.T) {
	img := &picsetgo.Image{Image: image.NewNRGBA(image.Rect(0, 0, 1, 1))}
	if err := picsetgo.Encode(shortWriter{}, img, "qoi", nil); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short write: %v", err)
	}
	opts := &picsetgo.EncodeOptions{FormatOptions: true}
	if err := picsetgo.Encode(io.Discard, img, "qoi", opts); !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) {
		t.Fatalf("options: %v", err)
	}
	for _, invalid := range []image.Image{&image.Gray{}, image.Black, (*image.NRGBA)(nil)} {
		if err := picsetgo.Encode(io.Discard, &picsetgo.Image{Image: invalid}, "qoi", nil); err == nil {
			t.Fatal("accepted invalid image")
		}
	}
}
