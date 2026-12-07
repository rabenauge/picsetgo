package jpegxl

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func readFixture(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestReferenceImages(t *testing.T) {
	for _, tc := range []struct {
		name      string
		tolerance int
	}{{"rgba8", 0}, {"gray16", 0}, {"lossy", 2 * 257}} {
		t.Run(tc.name, func(t *testing.T) {
			data := readFixture(t, tc.name+".jxl")
			got, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := DecodeConfig(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			want, err := png.Decode(bytes.NewReader(readFixture(t, tc.name+".png")))
			if err != nil {
				t.Fatal(err)
			}
			if got.Format != "jpegxl" || got.Bounds() != want.Bounds() ||
				cfg.Width != want.Bounds().Dx() || cfg.Height != want.Bounds().Dy() || cfg.ColorModel != got.ColorModel() {
				t.Fatalf("got format %q, bounds %v, config %v; ref %v", got.Format, got.Bounds(), cfg, want.Bounds())
			}
			for y := range cfg.Height {
				for x := range cfg.Width {
					p := straight64(got.At(x, y))
					q := straight64(want.At(x, y))
					for _, d := range []int{int(p.R) - int(q.R), int(p.G) - int(q.G), int(p.B) - int(q.B), int(p.A) - int(q.A)} {
						if max(d, -d) > tc.tolerance {
							t.Fatalf("pixel (%d,%d) = %v, reference %v", x, y, p, q)
						}
					}
				}
			}
		})
	}
}

func straight64(c color.Color) color.NRGBA64 {
	if p, ok := c.(color.NRGBA); ok {
		return color.NRGBA64{R: uint16(p.R) * 257, G: uint16(p.G) * 257, B: uint16(p.B) * 257, A: uint16(p.A) * 257}
	}
	return color.NRGBA64Model.Convert(c).(color.NRGBA64)
}

func TestAssociatedAlpha(t *testing.T) {
	decoded, err := (Decoder{}).Decode(readFixture(t, "alpha-premultiplied.jxl"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := decoded.Image.(*image.RGBA64); !ok {
		t.Fatalf("associated alpha has model %T", decoded.Image)
	}
	r, g, b, a := decoded.At(512, 512).RGBA()
	if r != 32723 || g != 16421 || b != 16315 || a != 32776 {
		t.Fatalf("associated RGBA sample = %d %d %d %d", r, g, b, a)
	}
}

func TestRotatedGrayscale16(t *testing.T) {
	data := readFixture(t, "gray16-rotated.jxl")
	decoded, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	got, ok := decoded.Image.(*image.Gray16)
	if !ok || cfg.ColorModel != color.Gray16Model || cfg.Width != 41 || cfg.Height != 51 {
		t.Fatalf("rotated grayscale returned %T %+v", decoded.Image, cfg)
	}
	want, err := png.Decode(bytes.NewReader(readFixture(t, "gray16.png")))
	if err != nil {
		t.Fatal(err)
	}
	for y := range cfg.Height {
		for x := range cfg.Width {
			if got.Gray16At(x, y) != want.At(y, 40-x) {
				t.Fatalf("unexpected rotated sample at (%d,%d)", x, y)
			}
		}
	}
}

func TestRejectTruncatedRaster(t *testing.T) {
	data := readFixture(t, "rgba8.jxl")
	for _, n := range []int{2, 5, len(data) / 2, len(data) - 1} {
		if _, err := (Decoder{}).Decode(data[:n]); err == nil {
			t.Fatalf("decoded truncated input of %d bytes", n)
		}
	}
}

func FuzzDecode(f *testing.F) {
	for _, name := range []string{"rgba8.jxl", "gray16.jxl", "lossy.jxl", "gray16-rotated.jxl"} {
		f.Add(readFixture(f, name))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = DecodeConfig(bytes.NewReader(data))
		_, _ = (Decoder{}).Decode(data)
	})
}
