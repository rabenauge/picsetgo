package jpeg2000_test

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
)

// The fixtures were encoded by Pillow/OpenJPEG. Use literal source samples so
// matching mistakes in our encoder and decoder cannot mask an import error.
func TestOpenJPEGFiles(t *testing.T) {
	for _, name := range []string{"rgba.jp2", "gray16.j2k"} {
		data, err := os.ReadFile("../../testimgs/jpeg2000/" + name)
		if err != nil {
			t.Fatal(err)
		}
		t.Run("serial/"+name, func(t *testing.T) {
			checkOpenJPEGFile(t, name, data)
		})
		t.Run("parallel/"+name, func(t *testing.T) {
			t.Parallel()
			checkOpenJPEGFile(t, name, data)
		})
	}
}

func checkOpenJPEGFile(t *testing.T, name string, data []byte) {
	t.Helper()
	img, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if name == "rgba.jp2" {
		if img.Format != "jp2" || img.Bounds() != image.Rect(0, 0, 16, 8) {
			t.Fatal(img.Format, img.Bounds())
		}
		for y := 0; y < 8; y++ {
			for x := 0; x < 16; x++ {
				want := color.NRGBA{uint8(x * 13), uint8(y * 17), uint8((x + y) * 7), uint8(x*16 + y)}
				if got := color.NRGBAModel.Convert(img.At(x, y)); got != want {
					t.Fatalf("(%d,%d)=%v want %v", x, y, got, want)
				}
			}
		}
		return
	}
	if img.Format != "j2k" || img.Bounds() != image.Rect(0, 0, 8, 4) {
		t.Fatal(img.Format, img.Bounds())
	}
	for y := 0; y < 4; y++ {
		for x, v := range []uint16{0, 1, 10000, 32767, 32768, 32769, 65000, 65535} {
			if got := img.At(x, y); got != (color.Gray16{Y: v}) {
				t.Fatalf("gray16(%d,%d)=%v want %d", x, y, got, v)
			}
		}
	}
}

func TestLosslessExport(t *testing.T) {
	src := image.NewNRGBA64(image.Rect(3, 5, 11, 14))
	src.SetNRGBA64(5, 6, color.NRGBA64{R: 65000, G: 256, B: 32769, A: 30000})
	for _, tc := range []struct{ format, signature string }{{"jp2", "\x00\x00\x00\x0cjP  \r\n\x87\n"}, {"j2k", "\xff\x4f\xff\x51"}} {
		data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, tc.format, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(data, []byte(tc.signature)) {
			t.Fatalf("missing %s signature", tc.format)
		}
		img, err := picsetgo.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if got := img.At(2, 1); got != src.At(5, 6) {
			t.Fatalf("%s pixel=%v want %v", tc.format, got, src.At(5, 6))
		}
	}
}

func TestStraightSamples8(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 29, 17))
	for i := range src.Pix {
		src.Pix[i] = byte(37*i + 9)
	}
	copy(src.Pix, []byte{211, 47, 19, 0, 237, 108, 149, 10})
	for _, name := range []string{"jp2", "j2k"} {
		b, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, name, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := picsetgo.DecodeWithLimits(b, picsetgo.DecodeLimits{})
		if err != nil {
			t.Fatal(err)
		}
		out, ok := got.Image.(*image.NRGBA)
		if !ok || !bytes.Equal(out.Pix, src.Pix) {
			t.Fatalf("%s changed straight RGB samples", name)
		}
	}
}
