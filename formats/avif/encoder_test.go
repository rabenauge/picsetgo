package avif_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"io"
	"strings"
	"testing"

	gavif "github.com/gen2brain/gav1d/avif"
	"github.com/rabenauge/picsetgo/formats/avif"

	"github.com/rabenauge/picsetgo"
)

func encodeImage() *picsetgo.Image {
	// Offset bounds exercise conversion of a cropped canvas.
	img := image.NewNRGBA(image.Rect(3, 5, 8, 8))
	for y := 5; y < 8; y++ {
		for x := 3; x < 8; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 128, A: 128})
		}
	}
	return &picsetgo.Image{Image: img}
}

func TestAVIFExport(t *testing.T) {
	info, err := picsetgo.ExportFormatByExtension(".AVIF")
	if err != nil {
		t.Fatal(err)
	}
	if info.Format != "avif" || info.MimeTypes[0] != "image/avif" || !info.SupportsPartialAlpha || !info.SupportsTransparency || info.SupportsAnimation || info.MaxBitDepth != 8 {
		t.Fatalf("capabilities=%+v", info)
	}
	src := encodeImage()
	before := bytes.Clone(src.Image.(*image.NRGBA).Pix)
	data, err := picsetgo.EncodeBytes(src, "avif", nil)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Format != "avif" || decoded.Bounds() != image.Rect(0, 0, 5, 3) {
		t.Fatalf("format=%s bounds=%v", decoded.Format, decoded.Bounds())
	}
	for y := 0; y < 3; y++ {
		for x := 0; x < 5; x++ {
			got := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
			for _, v := range []uint8{got.R, got.G, got.B, got.A} {
				if v < 124 || v > 132 {
					t.Fatalf("pixel (%d,%d)=%v, want approximately 128 per channel", x, y, got)
				}
			}
		}
	}
	if !bytes.Equal(before, src.Image.(*image.NRGBA).Pix) {
		t.Fatal("source pixels changed")
	}
	url, err := picsetgo.EncodeDataURLAs(src, "avif", nil)
	if err != nil || !strings.HasPrefix(url, "data:image/avif;base64,") {
		t.Fatalf("data URL=%q err=%v", url, err)
	}
}

type avifWriter struct {
	err   error
	short bool
}

func (w avifWriter) Write(p []byte) (int, error) {
	if w.short {
		return len(p) - 1, nil
	}
	return 0, w.err
}

func TestAVIFExportErrors(t *testing.T) {
	sentinel := errors.New("writer failed")
	for _, tc := range []struct {
		w    io.Writer
		want error
	}{
		{avifWriter{err: sentinel}, sentinel},
		{avifWriter{short: true}, io.ErrShortWrite},
	} {
		err := picsetgo.Encode(tc.w, encodeImage(), "avif", nil)
		var typed *picsetgo.EncodeError
		if !errors.Is(err, tc.want) || !errors.As(err, &typed) || typed.Format != "avif" {
			t.Fatalf("error=%v, want wrapped %v", err, tc.want)
		}
	}
	src := encodeImage()
	src.Frames = []picsetgo.AnimationFrame{{Image: src.Image}}
	var out bytes.Buffer
	if err := picsetgo.Encode(&out, src, "avif", &picsetgo.EncodeOptions{Animation: picsetgo.AnimationAllFrames}); !errors.Is(err, picsetgo.ErrAnimationNotSupported) || out.Len() != 0 {
		t.Fatalf("animation error=%v output=%d", err, out.Len())
	}
	if _, err := picsetgo.EncodeBytes(src, "avif", nil); err != nil || len(src.Frames) != 1 {
		t.Fatalf("primary image export=%v frames=%d", err, len(src.Frames))
	}
}

func TestAVIFEncodeOptions(t *testing.T) {
	src := encodeImage()
	defaults, err := picsetgo.EncodeBytes(src, "avif", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []any{(*avif.EncodeOptions)(nil), &avif.EncodeOptions{Speed: -1}, &avif.EncodeOptions{Quality: 60, Speed: 6}} {
		got, err := picsetgo.EncodeBytes(src, "avif", &picsetgo.EncodeOptions{FormatOptions: value})
		if err != nil || !bytes.Equal(got, defaults) {
			t.Fatalf("defaults differ: %v", err)
		}
	}
	for _, value := range []any{
		avif.EncodeOptions{}, &picsetgo.PNGOptions{}, "invalid",
		&avif.EncodeOptions{Quality: -1}, &avif.EncodeOptions{Quality: 101},
		&avif.EncodeOptions{QualityAlpha: -1}, &avif.EncodeOptions{QualityAlpha: 101},
		&avif.EncodeOptions{Speed: -2}, &avif.EncodeOptions{Speed: 11}, &avif.EncodeOptions{Threads: -1},
	} {
		var out bytes.Buffer
		err := picsetgo.Encode(&out, src, "avif", &picsetgo.EncodeOptions{FormatOptions: value})
		if !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) || out.Len() != 0 {
			t.Fatalf("options=%+v error=%v output=%d", value, err, out.Len())
		}
	}
}

func TestAVIFLosslessGrayAndAlpha(t *testing.T) {
	gray := image.NewGray(image.Rect(0, 0, 5, 3))
	copy(gray.Pix, []byte{0, 64, 128, 192, 255, 255, 192, 128, 64, 0, 16, 32, 48, 64, 80})
	rgba := image.NewNRGBA(image.Rect(3, 5, 8, 8))
	for y := 5; y < 8; y++ {
		for x := 3; x < 8; x++ {
			rgba.SetNRGBA(x, y, color.NRGBA{A: []uint8{0, 64, 128, 192, 255}[x-3]})
		}
	}
	for _, tc := range []struct {
		name string
		img  image.Image
		opts avif.EncodeOptions
	}{
		{"gray", gray, avif.EncodeOptions{Lossless: true, Speed: 10, Threads: 1}},
		{"alpha", rgba, avif.EncodeOptions{Quality: 30, QualityAlpha: 100, Speed: 10, Threads: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			before := tc.opts
			data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: tc.img}, "avif", &picsetgo.EncodeOptions{FormatOptions: &tc.opts})
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			for y := 0; y < 3; y++ {
				for x := 0; x < 5; x++ {
					want := color.NRGBAModel.Convert(tc.img.At(x+tc.img.Bounds().Min.X, y+tc.img.Bounds().Min.Y)).(color.NRGBA)
					got := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
					// Alpha quality 100 preserves alpha; color quality 30 is lossy.
					if (tc.name == "gray" && got != want) || got.A != want.A {
						t.Fatalf("pixel (%d,%d)=%v, want %v", x, y, got, want)
					}
				}
			}
			if tc.opts != before {
				t.Fatal("options changed")
			}
		})
	}
}

type unreadImage struct {
	rect image.Rectangle
	t    *testing.T
}

func (i unreadImage) Bounds() image.Rectangle { return i.rect }
func (i unreadImage) ColorModel() color.Model { return color.NRGBAModel }
func (i unreadImage) At(int, int) color.Color {
	i.t.Fatal("invalid dimensions reached pixel conversion")
	return color.NRGBA{}
}

func TestAVIFEncoderRejectsInvalidInputs(t *testing.T) {
	for _, rect := range []image.Rectangle{
		image.Rect(0, 0, 0, 1), image.Rect(0, 0, 10001, 10001), image.Rect(0, 0, 8193, 8193),
		image.Rect(0, 0, 65537, 1), image.Rect(0, 0, 1, 65537),
	} {
		var out bytes.Buffer
		err := (avif.Encoder{}).Encode(&out, &picsetgo.Image{Image: unreadImage{rect, t}}, nil)
		if err == nil || out.Len() != 0 {
			t.Fatalf("bounds=%v error=%v output=%d", rect, err, out.Len())
		}
	}
	for _, src := range []*picsetgo.Image{nil, {}, {Image: (*image.NRGBA)(nil)}} {
		if err := (avif.Encoder{}).Encode(io.Discard, src, nil); err == nil {
			t.Fatal("accepted nil image")
		}
	}
	for _, w := range []io.Writer{nil, (*bytes.Buffer)(nil)} {
		if err := (avif.Encoder{}).Encode(w, encodeImage(), nil); err == nil {
			t.Fatal("accepted nil writer")
		}
	}
}

func TestAVIFEncoderOddYCbCrCrop(t *testing.T) {
	for _, rect := range []image.Rectangle{image.Rect(1, 0, 5, 2), image.Rect(0, 1, 2, 5)} {
		for _, withAlpha := range []bool{false, true} {
			yuv := image.NewYCbCr(rect, image.YCbCrSubsampleRatio420)
			for i := range yuv.Y {
				yuv.Y[i] = 128
			}
			for i := range yuv.Cr {
				yuv.Cr[i] = 128
			}
			copy(yuv.Cb, []byte{64, 128, 192})
			var src image.Image = yuv
			if withAlpha {
				alpha := image.NewNYCbCrA(rect, image.YCbCrSubsampleRatio420)
				alpha.YCbCr = *yuv
				for i := range alpha.A {
					alpha.A[i] = 255
				}
				src = alpha
			}
			data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, "avif", &picsetgo.EncodeOptions{
				FormatOptions: &avif.EncodeOptions{Lossless: true, Speed: 10, Threads: 1},
			})
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := gavif.Decode(bytes.NewReader(data), gavif.Options{ToYCbCr: true})
			if err != nil {
				t.Fatal(err)
			}
			// Rebase the odd crop before subsampling: average 64/128 and
			// 128/192, yielding Cb 96 and 160 rather than copying 64 and 128.
			for i, want := range []uint8{96, 160} {
				x, y := 2*i, 0
				if rect.Min.Y == 1 {
					x, y = 0, 2*i
				}
				got := color.YCbCrModel.Convert(decoded.At(x, y)).(color.YCbCr).Cb
				if int(got) < int(want)-1 || int(got) > int(want)+1 {
					t.Fatalf("bounds=%v alpha=%v Cb[%d]=%d, want %d±1", rect, withAlpha, i, got, want)
				}
			}
		}
	}
}

func TestNRGBA64MatchesStraight8BitInput(t *testing.T) {
	r := image.Rect(3, 5, 20, 22)
	low, high := image.NewNRGBA(r), image.NewNRGBA64(r)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := color.NRGBA{R: 201, G: 75, B: 116, A: byte((x - r.Min.X) * 15)}
			low.SetNRGBA(x, y, c)
			high.SetNRGBA64(x, y, color.NRGBA64{R: uint16(c.R) * 257, G: uint16(c.G) * 257, B: uint16(c.B) * 257, A: uint16(c.A) * 257})
		}
	}
	encode := func(img image.Image) []byte {
		data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: img}, "avif", nil)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if !bytes.Equal(encode(low), encode(high)) {
		t.Fatal("16-bit conversion changed straight RGB at low alpha")
	}
}
