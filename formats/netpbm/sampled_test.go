package netpbm

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"testing"
)

func TestSampledDecodeOwnershipBoundsAndCancellation(t *testing.T) {
	data := []byte("P2\n2 1\n65535\n0 65535")
	h, e := InspectSamples(data)
	if e != nil || h.Width != 2 || h.Height != 1 || h.MaxSampleValue != 65535 {
		t.Fatal(h, e)
	}
	x, e := DecodeSamplesContext(context.Background(), data, PreviewOptions{})
	if e != nil {
		t.Fatal(e)
	}
	data[len(data)-1] = '0'
	if x.Unsigned[1] != 65535 || !bytes.Equal(x.Preview.Pix, []byte{0, 0, 0, 255, 255, 255, 255, 255}) {
		t.Fatal("returned arrays alias input", x)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = DecodeSamplesContext(ctx, []byte("P2\n1 1\n255\n0"), PreviewOptions{}); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	if _, e = DecodeSamplesContext(nil, data, PreviewOptions{}); e == nil {
		t.Fatal("nil context")
	}
	for _, b := range [][]byte{[]byte("P2\n16777217 1\n255\n0"), []byte("P2\n99999999999999999 1\n255\n0"), []byte("P6\n2147483647 2147483647\n65535\n")} {
		if _, e = InspectSamples(b); e == nil {
			t.Fatal("unsafe header accepted")
		}
	}
	for _, o := range []PreviewOptions{{RowOrder: "diagonal"}, {ToneMapping: "invalid"}} {
		if _, e = DecodeSamplesContext(context.Background(), []byte("Pf\n1 1\n-1\n\x00\x00\x00\x00"), o); e == nil {
			t.Fatal("invalid preview option")
		}
	}
}

func TestSampledPreviewReinterpretationKeepsNativeSamples(t *testing.T) {
	data := append([]byte("Pf\n1 2\n-1\n"), []byte{0, 0, 0, 0, 0, 0, 128, 63}...)
	src, e := DecodeSamplesContext(context.Background(), data, PreviewOptions{})
	if e != nil {
		t.Fatal(e)
	}
	got, e := RenderSamplesContext(context.Background(), src, PreviewOptions{RowOrder: "top-down", ToneMapping: "clip"})
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(got.Pix, []byte{0, 0, 0, 255, 255, 255, 255, 255}) || src.Floats[0] != 1 || src.Floats[1] != 0 || src.RowOrder != "bottom-up" {
		t.Fatal("reinterpretation mutated samples or lost orientation", got.Pix, src.Floats)
	}
	got.Pix[0] = 99
	if src.Preview.Pix[0] == 99 {
		t.Fatal("preview aliases source")
	}
	if _, e = RenderSamplesContext(context.Background(), src, PreviewOptions{Exposure: 1e300}); e != nil {
		t.Fatal("finite large exposure", e)
	}
	if _, e = RenderSamplesContext(context.Background(), nil, PreviewOptions{}); e == nil {
		t.Fatal("nil source accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = RenderSamplesContext(ctx, src, PreviewOptions{}); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}

func TestSampledPreviewExtremeScaleExposurePreservesLightAndRatios(t *testing.T) {
	for _, c := range []struct {
		name, magic, scale string
		values             []float32
		exposure           float64
		tone               string
		want               []byte
	}{
		{"positive-gray-exposure", "Pf", "1", []float32{1}, 1024, "reinhard", []byte{255, 255, 255, 255}},
		{"positive-gray-scale", "Pf", "1e300", []float32{math.MaxFloat32}, 0, "reinhard", []byte{255, 255, 255, 255}},
		{"cancelled-overflow", "Pf", "1e-300", []float32{1}, 1024, "reinhard", []byte{255, 255, 255, 255}},
		{"cancelled-underflow", "Pf", "1e300", []float32{math.MaxFloat32}, -1100, "reinhard", []byte{255, 255, 255, 255}},
		{"rgb-ratios", "PF", "1", []float32{1, 4, 0}, 1024, "reinhard", []byte{154, 255, 0, 255}},
		{"rgb-zero-negative", "PF", "1", []float32{0, -1, 1}, 1e300, "reinhard", []byte{0, 0, 255, 255}},
		{"all-negative", "PF", "1", []float32{-1, 0, -2}, 1e300, "reinhard", []byte{0, 0, 0, 255}},
		{"clip-mixed", "PF", "1e-300", []float32{0, 1, -1}, 1024, "clip", []byte{0, 255, 0, 255}},
		{"very-dark", "PF", "1e300", []float32{1, math.MaxFloat32, 0}, -1e300, "reinhard", []byte{0, 0, 0, 255}},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := []byte(c.magic + "\n1 1\n-" + c.scale + "\n")
			for _, v := range c.values {
				data = binary.LittleEndian.AppendUint32(data, math.Float32bits(v))
			}
			source, e := DecodeSamplesContext(context.Background(), data, PreviewOptions{Exposure: c.exposure, ToneMapping: c.tone})
			if e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(source.Preview.Pix, c.want) {
				t.Errorf("preview %v want %v", source.Preview.Pix, c.want)
			}
			before := append([]float32(nil), source.Floats...)
			rendered, e := RenderSamplesContext(context.Background(), source, PreviewOptions{Exposure: c.exposure, ToneMapping: c.tone})
			if e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(rendered.Pix, c.want) || !slices.Equal(source.Floats, before) {
				t.Errorf("render %v want %v or native samples mutated", rendered.Pix, c.want)
			}
		})
	}
}
