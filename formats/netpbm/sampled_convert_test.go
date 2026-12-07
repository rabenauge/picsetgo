package netpbm

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"math"
	"testing"
)

type sampleCancelImage struct {
	*image.NRGBA
	cancel context.CancelFunc
}

func (i sampleCancelImage) NRGBAAt(x, y int) color.NRGBA { i.cancel(); return i.NRGBA.NRGBAAt(x, y) }

type sampleGenericImage struct {
	rect  image.Rectangle
	pixel color.Color
}

func (i sampleGenericImage) Bounds() image.Rectangle { return i.rect }
func (i sampleGenericImage) At(int, int) color.Color { return i.pixel }
func (i sampleGenericImage) ColorModel() color.Model { return color.RGBAModel }

func TestSampledConvertBoundsGenericModelAndOwnedOutput(t *testing.T) {
	input := image.NewNRGBA(image.Rect(5, -2, 7, -1))
	copy(input.Pix, []byte{255, 0, 0, 255, 0, 255, 0, 255})
	maxval := 65535
	r, e := ConvertSamplesContext(context.Background(), input, SampleConvertOptions{FormatID: "netpbm.ppm", ModeID: "raw", MaxSampleValue: &maxval})
	if e != nil {
		t.Fatal(e)
	}
	want := []uint16{65535, 0, 0, 0, 65535, 0}
	if len(r.Unsigned) != len(want) {
		t.Fatal("nonzero image bounds", r.Header)
	}
	for i, v := range want {
		if r.Unsigned[i] != v {
			t.Fatal("wrong coordinate/sample", i, r.Unsigned)
		}
	}
	if !bytes.Equal(r.Preview.Pix, input.Pix) || r.Header.Width != 2 || r.Header.Height != 1 {
		t.Fatal("translated preview", r.Preview.Pix)
	}
	input.Pix[0] = 0
	if r.Preview.Pix[0] != 255 || r.Unsigned[0] != 65535 {
		t.Fatal("result aliases input")
	}
	generic := sampleGenericImage{rect: image.Rect(-1, 2, 0, 3), pixel: color.RGBA{R: 128, A: 128}}
	r, e = ConvertSamplesContext(context.Background(), generic, SampleConvertOptions{FormatID: "netpbm.pam", ModeID: "rgb-alpha", MaxSampleValue: &maxval})
	if e != nil {
		t.Fatal(e)
	}
	want = []uint16{65535, 0, 0, 32896}
	for i, v := range want {
		if r.Unsigned[i] != v {
			t.Fatal("premultiplied input model lost straight color/alpha", r.Unsigned)
		}
	}
}
func TestSampledConvertValidationAndCancellation(t *testing.T) {
	input := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	copy(input.Pix, []byte{255, 0, 0, 255, 0, 255, 0, 128})
	options := SampleConvertOptions{FormatID: "netpbm.pam", ModeID: "rgb-alpha"}
	if r, e := ConvertSamplesContext(nil, input, options); e == nil || r != nil {
		t.Fatal("nil context accepted")
	}
	var typedNil *image.NRGBA
	if r, e := ConvertSamplesContext(context.Background(), typedNil, options); e == nil || r != nil {
		t.Fatal("typed nil input accepted")
	}
	if r, e := ConvertSamplesContext(context.Background(), nil, options); e == nil || r != nil {
		t.Fatal("nil input accepted")
	}
	for _, rect := range []image.Rectangle{image.Rect(0, 0, 0, 1), image.Rect(0, 0, math.MaxInt, 2)} {
		if r, e := ConvertSamplesContext(context.Background(), sampleGenericImage{rect: rect, pixel: color.NRGBA{}}, options); e == nil || r != nil {
			t.Fatal("unsafe bounds accepted", rect)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r, e := ConvertSamplesContext(ctx, input, options); !errors.Is(e, context.Canceled) || r != nil {
		t.Fatal("initial cancellation", r, e)
	}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	if r, e := ConvertSamplesContext(ctx, sampleCancelImage{input, cancel}, options); !errors.Is(e, context.Canceled) || r != nil {
		t.Fatal("in-flight cancellation", r, e)
	}
	for _, bad := range []SampleConvertOptions{{FormatID: "unknown", ModeID: "raw"}, {FormatID: "netpbm.pam", ModeID: "unknown"}, {FormatID: "netpbm.pgm", ModeID: "unknown"}, {FormatID: "netpbm.pbm", ModeID: "raw", Dither: "unknown"}, {FormatID: "netpbm.pfm", ModeID: "unknown"}} {
		if r, e := ConvertSamplesContext(context.Background(), input, bad); e == nil || r != nil {
			t.Fatal("invalid target/options accepted", bad)
		}
	}
}
