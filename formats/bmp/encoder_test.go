package bmp_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"io"
	"reflect"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/bmp"
	xbmp "golang.org/x/image/bmp"
)

func TestBMPExportRegistration(t *testing.T) {
	info, err := picsetgo.ExportFormatByExtension(".BMP")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(info.FormatInfo, (bmp.Decoder{}).FormatInfo()) ||
		info.MaxBitDepth != 8 || info.SupportsAnimation || info.SupportsTransparency || info.SupportsPartialAlpha {
		t.Fatalf("unexpected BMP export info: %+v", info)
	}
}

func TestBMPExportMattesAlpha(t *testing.T) {
	source := image.NewNRGBA(image.Rect(-3, 2, 2, 6))
	rect := image.Rect(-2, 3, 1, 5)
	crop := source.SubImage(rect).(*image.NRGBA)
	input := []color.NRGBA{
		{R: 23, G: 77, B: 161, A: 255}, {R: 255, A: 128}, {G: 34, B: 5},
		{G: 255, A: 128}, {B: 255, A: 128}, {R: 65, G: 17, B: 213, A: 255},
	}
	for i, c := range input {
		crop.SetNRGBA(rect.Min.X+i%3, rect.Min.Y+i/3, c)
	}
	data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: crop}, "bmp", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []color.NRGBA{
		{R: 23, G: 77, B: 161, A: 255}, {R: 255, G: 127, B: 127, A: 255}, {R: 255, G: 255, B: 255, A: 255},
		{R: 127, G: 255, B: 127, A: 255}, {R: 127, G: 127, B: 255, A: 255}, {R: 65, G: 17, B: 213, A: 255},
	}
	for name, decode := range map[string]func(io.Reader) (image.Image, error){
		"picsetgo": bmp.Decode,
		"x/image":  xbmp.Decode,
	} {
		t.Run(name, func(t *testing.T) {
			decoded, err := decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if got := decoded.Bounds(); got != image.Rect(0, 0, 3, 2) {
				t.Fatalf("bounds = %v, want (0,0)-(3,2)", got)
			}
			for i, c := range want {
				if got := color.NRGBAModel.Convert(decoded.At(i%3, i/3)); got != c {
					t.Errorf("pixel %d = %v, want %v", i, got, c)
				}
			}
		})
	}
	if got := crop.NRGBAAt(-1, 3); got != input[1] {
		t.Fatalf("source pixel changed to %v, want %v", got, input[1])
	}
}

func TestBMPExportKeepsPaletteIndices(t *testing.T) {
	rect := image.Rect(4, -2, 7, 0)
	source := image.NewPaletted(image.Rect(3, -3, 8, 1), color.Palette{
		color.NRGBA{R: 42, G: 61, B: 102, A: 255},
		color.NRGBA{R: 255, A: 128},
		color.NRGBA{R: 42, G: 61, B: 102, A: 255},
	})
	crop := source.SubImage(rect).(*image.Paletted)
	indices := []uint8{2, 1, 0, 0, 2, 1}
	for i, idx := range indices {
		crop.SetColorIndex(rect.Min.X+i%3, rect.Min.Y+i/3, idx)
	}
	data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: crop}, "bmp", nil)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := (bmp.Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	indexed, ok := decoded.Image.(*image.Paletted)
	if !ok {
		t.Fatalf("decoded image = %T, want *image.Paletted", decoded.Image)
	}
	if !bytes.Equal(indexed.Pix, indices) {
		t.Errorf("indices = %v, want %v", indexed.Pix, indices)
	}
	if len(indexed.Palette) != 3 {
		t.Fatalf("palette length = %d, want 3", len(indexed.Palette))
	}
	if got, want := color.NRGBAModel.Convert(indexed.Palette[1]), (color.NRGBA{R: 255, G: 127, B: 127, A: 255}); got != want {
		t.Errorf("palette color = %v, want %v", got, want)
	}
	if got, want := crop.Palette[1], (color.NRGBA{R: 255, A: 128}); got != want {
		t.Errorf("source palette color changed to %v, want %v", got, want)
	}
}

func TestBMPExportEncodesGrayAsIndexed(t *testing.T) {
	source := image.NewGray(image.Rect(-2, -1, 3, 3))
	source.SetGray(0, 0, color.Gray{Y: 31})
	source.SetGray(1, 1, color.Gray{Y: 201})
	crop := source.SubImage(image.Rect(0, 0, 2, 2))
	data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: crop}, "bmp", nil)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := xbmp.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	indexed, ok := decoded.(*image.Paletted)
	if !ok {
		t.Fatalf("decoded image = %T, want *image.Paletted", decoded)
	}
	if want := []uint8{31, 0, 0, 201}; !bytes.Equal(indexed.Pix, want) {
		t.Errorf("indices = %v, want %v", indexed.Pix, want)
	}
	if got := color.GrayModel.Convert(indexed.At(1, 1)); got != (color.Gray{Y: 201}) {
		t.Errorf("decoded gray = %v, want 201", got)
	}
}

func TestBMPExportReduces16BitSamples(t *testing.T) {
	source := image.NewNRGBA64(image.Rect(8, -9, 10, -8))
	source.SetNRGBA64(8, -9, color.NRGBA64{R: 0x12ab, G: 0xd5ef, B: 0x8934, A: 0xffff})
	source.SetNRGBA64(9, -9, color.NRGBA64{G: 0xffff, A: 0x8000})
	data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: source}, "bmp", nil)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := bmp.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for x, want := range []color.NRGBA{
		{R: 0x12, G: 0xd5, B: 0x89, A: 255}, {R: 127, G: 255, B: 127, A: 255},
	} {
		if got := color.NRGBAModel.Convert(decoded.At(x, 0)); got != want {
			t.Errorf("pixel %d = %v, want %v", x, got, want)
		}
	}
}

func TestBMPExportRejectsOptionsAndEmptyImagesBeforeWriting(t *testing.T) {
	var dst bytes.Buffer
	source := &picsetgo.Image{Image: image.NewGray(image.Rect(0, 0, 1, 1))}
	opts := &picsetgo.EncodeOptions{FormatOptions: 42}
	if err := picsetgo.Encode(&dst, source, "bmp", opts); !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) {
		t.Fatalf("encode error = %v, want ErrInvalidEncodeOptions", err)
	}
	if err := picsetgo.Encode(&dst, &picsetgo.Image{Image: image.NewGray(image.Rectangle{})}, "bmp", nil); err == nil {
		t.Fatal("empty image encoded successfully")
	}
	if dst.Len() != 0 {
		t.Fatalf("wrote %d bytes before reporting errors", dst.Len())
	}
}

type shortBMPWriter struct{}

func (shortBMPWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }

func TestBMPExportReportsShortWrites(t *testing.T) {
	source := &picsetgo.Image{Image: image.NewGray(image.Rect(0, 0, 1, 1))}
	if err := picsetgo.Encode(shortBMPWriter{}, source, "bmp", nil); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("encode error = %v, want io.ErrShortWrite", err)
	}
}
