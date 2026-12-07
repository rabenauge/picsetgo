package zxspectrum_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"io"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/formats/zxspectrum"
)

// Dropping hidden-RGB cell checks, counting transparent colors globally, or
// changing issue order fails these independently produced analysis references.
func TestSpectrumPublicAnalyzeOriginalReferences(t *testing.T) {
	r := references(t)
	for _, c := range r.Analyze {
		t.Run(c.Name, func(t *testing.T) {
			var target zxspectrum.Target
			if e := json.Unmarshal(c.Target, &target); e != nil {
				t.Fatal(e)
			}
			a, e := zxspectrum.AnalyzeContext(context.Background(), sourceImage(r.Images[c.Image]), target)
			if e != nil {
				t.Fatal(e)
			}
			jsonEqual(t, a, c.Expected.Value)
		})
	}
}

// Wrong diffusion arithmetic, generic palette mapping or native cell reduction
// changes actual encoded bytes, canonical pixels/indices or report here.
func TestSpectrumPublicConvertOriginalReferences(t *testing.T) {
	r := references(t)
	for _, c := range r.Convert {
		t.Run(c.Name, func(t *testing.T) {
			var target zxspectrum.Target
			var options zxspectrum.ConvertOptions
			if e := json.Unmarshal(c.Target, &target); e != nil {
				t.Fatal(e)
			}
			if e := json.Unmarshal(c.Options, &options); e != nil {
				t.Fatal(e)
			}
			img := sourceImage(r.Images[c.Image])
			before := digest(img.Pix)
			result, e := zxspectrum.ConvertContext(context.Background(), img, target, options)
			if !c.Expected.Accepted {
				if e == nil || !strings.Contains(e.Error(), c.Expected.Error.Message) {
					t.Fatalf("conversion error %v", e)
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			checkDecoded(t, result.Document, c.Expected.Value.Decoded)
			jsonEqual(t, result.Steps, c.Expected.Value.Steps)
			var out bytes.Buffer
			d := result.Document
			if _, e = zxspectrum.EncodeContext(context.Background(), &out, d.Pixels, zxspectrum.EncodeOptions{FormatID: d.FormatID, Bitmap: d.Bitmap, Attributes: d.Attributes}); e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(out.Bytes(), c.Expected.Value.Data) {
				t.Fatal("canonical native bytes mismatch")
			}
			if digest(img.Pix) != before {
				t.Fatal("source modified")
			}
		})
	}
}
func TestSpectrumPublicAnalyzeConvertBoundsCancellationAndProfileOwnership(t *testing.T) {
	base := image.NewNRGBA(image.Rect(0, 0, 256, 192))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := zxspectrum.AnalyzeContext(ctx, base, zxspectrum.Target{}); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	if _, e := zxspectrum.ConvertContext(ctx, base, zxspectrum.Target{}, zxspectrum.ConvertOptions{}); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	for _, op := range []string{"analyze", "convert"} {
		ctx, cancel := context.WithCancel(context.Background())
		ci := &cancellingImage{Image: base, cancel: cancel}
		var e error
		if op == "analyze" {
			_, e = zxspectrum.AnalyzeContext(ctx, ci, zxspectrum.Target{})
		} else {
			_, e = zxspectrum.ConvertContext(ctx, ci, zxspectrum.Target{}, zxspectrum.ConvertOptions{})
		}
		cancel()
		if !errors.Is(e, context.Canceled) {
			t.Fatalf("%s mid-scan cancellation: %v", op, e)
		}
	}
	for _, target := range []zxspectrum.Target{{FormatID: "foreign"}, {ModeID: "bad"}, {Profile: &zxspectrum.Profile{PaletteID: strings.Repeat("x", 129)}}} {
		if _, e := zxspectrum.AnalyzeContext(context.Background(), base, target); e == nil {
			t.Fatal("invalid analysis target")
		}
		if _, e := zxspectrum.ConvertContext(context.Background(), base, target, zxspectrum.ConvertOptions{}); e == nil {
			t.Fatal("invalid conversion target")
		}
	}
	for _, o := range []zxspectrum.ConvertOptions{{Resize: "bilinear"}, {Dither: "random"}} {
		if _, e := zxspectrum.ConvertContext(context.Background(), base, zxspectrum.Target{}, o); e == nil {
			t.Fatal("unsupported conversion option")
		}
	}
	var nilImage *image.NRGBA
	for _, img := range []image.Image{nil, nilImage, image.NewNRGBA(image.Rectangle{}), hugeImage{image.Rect(0, 0, 16385, 1)}, hugeImage{image.Rect(0, 0, 4097, 4097)}} {
		if _, e := zxspectrum.AnalyzeContext(context.Background(), img, zxspectrum.Target{}); e == nil {
			t.Fatal("invalid analysis image")
		}
		if _, e := zxspectrum.ConvertContext(context.Background(), img, zxspectrum.Target{}, zxspectrum.ConvertOptions{Resize: "nearest"}); e == nil {
			t.Fatal("invalid conversion image")
		}
	}
	for _, size := range [][2]int{{0, 1}, {-1, 1}, {16385, 1}, {4097, 4097}} {
		if _, e := zxspectrum.ConversionBytes(size[0], size[1]); e == nil {
			t.Fatal("invalid allowance geometry")
		}
	}
	if n, e := zxspectrum.ConversionBytes(256, 192); e != nil || n < 2*(5*256*192+6912) {
		t.Fatalf("conversion allowance %d,%v", n, e)
	}
	if n := zxspectrum.AnalysisBytes(); n < 2<<20 {
		t.Fatalf("analysis allowance %d", n)
	}
	flag := false
	target := zxspectrum.Target{Profile: &zxspectrum.Profile{Hardware: "foreign-profile", VideoStandard: "ntsc", Interlaced: &flag}}
	r, e := zxspectrum.ConvertContext(context.Background(), base, target, zxspectrum.ConvertOptions{})
	if e != nil {
		t.Fatal(e)
	}
	flag = true
	target.Profile.Hardware = "changed"
	if r.Document.Profile.Hardware != "foreign-profile" || *r.Document.Profile.Interlaced {
		t.Fatal("conversion retained profile pointer")
	}
	if len(r.Document.Warnings) != 0 {
		t.Fatal("explicit profile treated as absent")
	}
	// Reusing the returned native output must not depend on source lifetime.
	clear(base.Pix)
	if _, e := zxspectrum.EncodeContext(context.Background(), io.Discard, r.Document.Pixels, zxspectrum.EncodeOptions{FormatID: zxspectrum.FormatID, Bitmap: r.Document.Bitmap, Attributes: r.Document.Attributes}); e != nil {
		t.Fatal(e)
	}
}

type hugeImage struct{ bounds image.Rectangle }

func (i hugeImage) ColorModel() color.Model { return color.NRGBAModel }
func (i hugeImage) Bounds() image.Rectangle { return i.bounds }
func (i hugeImage) At(x, y int) color.Color {
	panic("oversized source must be rejected before sampling")
}

func TestSpectrumPublicConversionNonzeroOriginAndDefaults(t *testing.T) {
	r := references(t)
	img := sourceImage(r.Images["gradient"])
	shift := &image.NRGBA{Pix: img.Pix, Stride: img.Stride, Rect: img.Rect.Add(image.Pt(-50, 91))}
	for _, dither := range []string{"", "bayer2", "bayer4", "floyd-steinberg"} {
		name := "gradient/" + dither + "/none"
		if dither == "" {
			name = "gradient/none/none"
		}
		found := false
		for _, c := range r.Convert {
			if c.Name == name {
				var target zxspectrum.Target
				if e := json.Unmarshal(c.Target, &target); e != nil {
					t.Fatal(e)
				}
				result, e := zxspectrum.ConvertContext(context.Background(), shift, target, zxspectrum.ConvertOptions{Dither: dither})
				if e != nil {
					t.Fatal(e)
				}
				checkDecoded(t, result.Document, c.Expected.Value.Decoded)
				found = true
				break
			}
		}
		if !found {
			t.Fatal("missing conversion reference")
		}
	}
	if _, e := zxspectrum.AnalyzeContext(nil, img, zxspectrum.Target{}); e == nil {
		t.Fatal("nil context analysis")
	}
	if _, e := zxspectrum.ConvertContext(nil, img, zxspectrum.Target{}, zxspectrum.ConvertOptions{}); e == nil {
		t.Fatal("nil context conversion")
	}
}
