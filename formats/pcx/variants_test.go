package pcx

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestRGB24PixelByteIsNotVGAPaletteMarker(t *testing.T) {
	const width = 258
	header := makePCXHeader(5, 1, 8, 3, width, 1, nil)
	raster := append(bytes.Repeat([]byte{10}, width), bytes.Repeat([]byte{20}, width)...)
	raster = append(raster, bytes.Repeat([]byte{30}, width)...)
	// This ordinary red-channel sample happens to lie 769 bytes before EOF.
	// RGB data must not be shortened as if a 256-color palette followed it.
	raster[len(raster)-769] = 12
	data := append(header, raster...)
	original := bytes.Clone(data)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, width, 1) {
		t.Fatalf("bounds=%v", img.Bounds())
	}
	encoded, err := picsetgo.EncodePNG(img)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	for x := 0; x < width; x++ {
		want := color.NRGBA{10, 20, 30, 255}
		if x == 5 {
			want.R = 12
		}
		for name, decoded := range map[string]image.Image{"decoded": img.Image, "PNG": exported} {
			if got := color.NRGBAModel.Convert(decoded.At(x, 0)); got != want {
				t.Errorf("%s pixel(%d,0)=%v, want %v", name, x, got, want)
			}
		}
	}
	if !bytes.Equal(data, original) {
		t.Fatal("decode or export mutated input")
	}
}

func TestPCXFallbackPalettes(t *testing.T) {
	for _, tc := range []struct {
		name        string
		bits, width int
		palette     [][3]byte
		raster      []byte
		want        []color.NRGBA
	}{
		{"monochrome default", 1, 3, nil, []byte{0xa0, 0}, []color.NRGBA{{255, 255, 255, 255}, {0, 0, 0, 255}, {255, 255, 255, 255}}},
		{"packed EGA default", 4, 4, nil, []byte{0x16, 0xc1, 0xef}, []color.NRGBA{{0, 0, 170, 255}, {170, 85, 0, 255}, {255, 255, 85, 255}, {255, 255, 255, 255}}},
		{"indexed header and gray fallback", 8, 4, [][3]byte{{10, 20, 30}, {40, 50, 60}}, []byte{0, 1, 16, 0xc1, 255}, []color.NRGBA{{10, 20, 30, 255}, {40, 50, 60, 255}, {16, 16, 16, 255}, {255, 255, 255, 255}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := append(makePCXHeader(5, 1, tc.bits, 1, tc.width, 1, tc.palette), tc.raster...)
			img, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			for x, want := range tc.want {
				if got := color.NRGBAModel.Convert(img.Image.At(x, 0)); got != want {
					t.Errorf("pixel(%d,0)=%v, want %v", x, got, want)
				}
			}
		})
	}
}

func TestPCXPlanarThreePlanesAndRowPadding(t *testing.T) {
	palette := [][3]byte{{0, 0, 0}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0}, {0, 0, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255}}
	// Width nine spans two bytes. Set all seven padding bits in every plane
	// on the first row; the second row must still start at its own plane data.
	raster := []byte{
		0x80, 0xc1, 0xff, 0x40, 0xc1, 0xff, 0x20, 0xc1, 0xff,
		0x10, 0, 0x10, 0, 0x10, 0,
	}
	data := append(makePCXHeader(5, 1, 1, 3, 9, 2, palette), raster...)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 9, 2) {
		t.Fatalf("bounds=%v", img.Bounds())
	}
	special := map[image.Point]color.NRGBA{
		{0, 0}: {255, 0, 0, 255}, {1, 0}: {0, 255, 0, 255}, {2, 0}: {0, 0, 255, 255},
		{8, 0}: {255, 255, 255, 255}, {3, 1}: {255, 255, 255, 255},
	}
	for y := 0; y < 2; y++ {
		for x := 0; x < 9; x++ {
			want, ok := special[image.Pt(x, y)]
			if !ok {
				want = color.NRGBA{A: 255}
			}
			if got := color.NRGBAModel.Convert(img.Image.At(x, y)); got != want {
				t.Errorf("pixel(%d,%d)=%v, want %v", x, y, got, want)
			}
		}
	}
}

func TestPCXMaximumRunAndEscapedLiterals(t *testing.T) {
	// 63 copies of index 192 and one escaped 255 fill an even-sized row.
	data := append(makePCXHeader(5, 1, 8, 1, 64, 1, nil), 0xff, 0xc0, 0xc1, 0xff)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 64, 1) {
		t.Fatalf("bounds=%v", img.Bounds())
	}
	for x := 0; x < 64; x++ {
		want := color.NRGBA{192, 192, 192, 255}
		if x == 63 {
			want = color.NRGBA{255, 255, 255, 255}
		}
		if got := color.NRGBAModel.Convert(img.Image.At(x, 0)); got != want {
			t.Errorf("pixel %d=%v, want %v", x, got, want)
		}
	}
}
