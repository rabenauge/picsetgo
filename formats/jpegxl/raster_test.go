package jpegxl

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo/internal/gojxl/jxl"
)

func TestRasterizeGray16Orientation(t *testing.T) {
	samples := []uint16{1, 256, 513, 65534, 32768, 1024}
	p := &jxl.Plane{W: 2, H: 3, Pix: make([]float32, len(samples))}
	for i, v := range samples {
		p.Pix[i] = float32(v) / 65535
	}
	f := &jxl.Frame{Width: 2, Height: 3, Color: [3]*jxl.Plane{p, p, p}}
	h := &jxl.ImageHeader{
		Size:     jxl.SizeHeader{Width: 2, Height: 3},
		BitDepth: jxl.BitDepth{BitsPerSample: 16},
		Colour:   jxl.ColourEncoding{ColourSpace: jxl.CSGrey},
	}
	for i, order := range [][6]int{
		{0, 1, 2, 3, 4, 5},
		{1, 0, 3, 2, 5, 4},
		{5, 4, 3, 2, 1, 0},
		{4, 5, 2, 3, 0, 1},
		{0, 2, 4, 1, 3, 5},
		{4, 2, 0, 5, 3, 1},
		{5, 3, 1, 4, 2, 0},
		{1, 3, 5, 0, 2, 4},
	} {
		h.Orientation = uint32(i + 1)
		img, err := rasterize(h, f)
		if err != nil {
			t.Fatalf("orientation %d: %v", h.Orientation, err)
		}
		gray, ok := img.(*image.Gray16)
		if !ok {
			t.Fatalf("orientation %d: got %T, want *image.Gray16", h.Orientation, img)
		}
		wantBounds := image.Rect(0, 0, 2, 3)
		if h.Orientation > 4 {
			wantBounds = image.Rect(0, 0, 3, 2)
		}
		if gray.Bounds() != wantBounds {
			t.Fatalf("orientation %d: bounds %v, want %v", h.Orientation, gray.Bounds(), wantBounds)
		}
		var got, want []uint16
		for j, k := range order {
			got = append(got, binary.BigEndian.Uint16(gray.Pix[2*j:]))
			want = append(want, samples[k])
		}
		if !slices.Equal(got, want) {
			t.Errorf("orientation %d: samples %v, want %v", h.Orientation, got, want)
		}
	}
}

func TestRasterizeAssociatedAlpha(t *testing.T) {
	h := &jxl.ImageHeader{
		Size:        jxl.SizeHeader{Width: 2, Height: 1},
		Orientation: 2,
		BitDepth:    jxl.BitDepth{BitsPerSample: 8},
		ExtraChannels: []jxl.ExtraChannelInfo{
			{Type: jxl.ECDepth},
			{Type: jxl.ECAlpha, BitDepth: jxl.BitDepth{BitsPerSample: 16}, AlphaAssociated: true},
		},
	}
	f := &jxl.Frame{Width: 2, Height: 1,
		Color: [3]*jxl.Plane{
			{W: 2, H: 1, Pix: []float32{0.25, 0.5}},
			{W: 2, H: 1, Pix: []float32{0.75, -1}},
			{W: 2, H: 1, Pix: []float32{0.125, float32(math.NaN())}},
		},
		EC: []*jxl.Plane{nil, {W: 2, H: 1, Pix: []float32{0.5, 0}}},
	}
	img, err := rasterize(h, f)
	if err != nil {
		t.Fatal(err)
	}
	rgba, ok := img.(*image.RGBA64)
	if !ok || rasterModel(h) != color.RGBA64Model {
		t.Fatalf("image and model = %T, %v, want RGBA64", img, rasterModel(h))
	}
	if got := rgba.RGBA64At(0, 0); got != (color.RGBA64{}) {
		t.Errorf("transparent pixel = %#v, want zero", got)
	}
	want := color.RGBA64{R: 16384, G: 32768, B: 8192, A: 32768}
	if got := rgba.RGBA64At(1, 0); got != want {
		t.Errorf("associated pixel = %#v, want %#v", got, want)
	}

	h.ExtraChannels[1].BitDepth.BitsPerSample = 8
	img, err = rasterize(h, f)
	if err != nil {
		t.Fatal(err)
	}
	rgba8, ok := img.(*image.RGBA)
	if !ok || rasterModel(h) != color.RGBAModel {
		t.Fatalf("image and model = %T, %v, want RGBA", img, rasterModel(h))
	}
	want8 := color.RGBA{R: 64, G: 128, B: 32, A: 128}
	if got := rgba8.RGBAAt(1, 0); got != want8 {
		t.Errorf("associated pixel = %#v, want %#v", got, want8)
	}
}

func TestRasterizeStraightGrayAlpha(t *testing.T) {
	h := &jxl.ImageHeader{
		Size:        jxl.SizeHeader{Width: 1, Height: 1},
		Orientation: 1,
		BitDepth:    jxl.BitDepth{BitsPerSample: 8},
		Colour:      jxl.ColourEncoding{ColourSpace: jxl.CSGrey},
		ExtraChannels: []jxl.ExtraChannelInfo{
			{Type: jxl.ECAlpha, BitDepth: jxl.BitDepth{BitsPerSample: 8}},
		},
	}
	p := &jxl.Plane{W: 1, H: 1, Pix: []float32{0.5}}
	f := &jxl.Frame{Width: 1, Height: 1, Color: [3]*jxl.Plane{p, p, p},
		EC: []*jxl.Plane{{W: 1, H: 1, Pix: []float32{0}}},
	}
	img, err := rasterize(h, f)
	if err != nil {
		t.Fatal(err)
	}
	nrgba, ok := img.(*image.NRGBA)
	if !ok || rasterModel(h) != color.NRGBAModel {
		t.Fatalf("image and model = %T, %v, want NRGBA", img, rasterModel(h))
	}
	want := color.NRGBA{R: 128, G: 128, B: 128}
	if got := nrgba.NRGBAAt(0, 0); got != want {
		t.Errorf("straight alpha pixel = %#v, want %#v", got, want)
	}

	h.ExtraChannels[0].BitDepth = jxl.BitDepth{BitsPerSample: 16}
	f.EC[0].Pix[0] = float32(257) / 65535
	img, err = rasterize(h, f)
	if err != nil {
		t.Fatal(err)
	}
	nrgba16, ok := img.(*image.NRGBA64)
	if !ok || rasterModel(h) != color.NRGBA64Model {
		t.Fatalf("image and model = %T, %v, want NRGBA64", img, rasterModel(h))
	}
	want16 := color.NRGBA64{R: 32768, G: 32768, B: 32768, A: 257}
	if got := nrgba16.NRGBA64At(0, 0); got != want16 {
		t.Errorf("straight alpha pixel = %#v, want %#v", got, want16)
	}
}
