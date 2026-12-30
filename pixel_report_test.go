package picsetgo_test

import (
	"context"
	"errors"
	"image"
	"image/color"
	"strings"
	"testing"

	p "github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
)

func TestPixelReportRoundTrip(t *testing.T) {
	src := image.NewNRGBA64(image.Rect(3, 5, 6, 6))
	src.SetNRGBA64(3, 5, color.NRGBA64{R: 0x2345, A: 0x8123})
	src.SetNRGBA64(4, 5, color.NRGBA64{B: 65535})
	src.SetNRGBA64(5, 5, color.NRGBA64{G: 0x2345, A: 65535})
	img := &p.Image{Image: src}
	for _, format := range []string{"png", "tiff", "jpeg", "qoi"} {
		t.Run(format, func(t *testing.T) {
			data, err := p.EncodeBytes(img, format, nil)
			if err != nil {
				t.Fatal(err)
			}
			r, err := p.CompareEncodedPixels(t.Context(), img, format, data, p.DecodeLimits{})
			if err != nil || r.ComparedPixels != 3 || r.Source.SampleBits != 16 {
				t.Fatal(r, err)
			}
			switch format {
			case "png", "tiff":
				if r.Status != p.PixelsIdentical || r.ChangedPixels != 0 {
					t.Fatal(r)
				}
			case "jpeg":
				if r.Status != p.PixelsChanged || r.AlphaChanges != 2 || r.LostTransparency != 2 || r.LostPartialAlpha != 1 || r.MaxAlphaDelta != 65535 || r.ColorChanges == 0 || r.Output.SampleBits != 8 {
					t.Fatal(r)
				}
			case "qoi":
				if r.Status != p.PixelsChanged || r.ColorChanges == 0 || r.Output.SampleBits != 8 || r.MaxRGBDelta > 256 {
					t.Fatal(r)
				}
			}
		})
	}
}

func TestPixelReportPrecisionAndHiddenColor(t *testing.T) {
	a := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	a.SetNRGBA(0, 0, color.NRGBA{R: 37, A: 1})
	a.SetNRGBA(1, 0, color.NRGBA{R: 17})
	b := image.NewNRGBA64(a.Bounds())
	b.SetNRGBA64(0, 0, color.NRGBA64{R: 37 * 257, A: 257})
	b.SetNRGBA64(1, 0, color.NRGBA64{R: 17 * 257})
	compare := func() p.PixelReport {
		r, err := p.ComparePixels(t.Context(), &p.Image{Image: a}, &p.Image{Image: b})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := compare(); r.Status != p.PixelsIdentical {
		t.Fatal(r)
	}
	b.SetNRGBA64(1, 0, color.NRGBA64{})
	if r := compare(); r.Status != p.PixelsChanged || r.HiddenRGBChanges != 1 || r.MaxRGBDelta != 17*257 || r.AlphaChanges != 0 || r.ChangedPixels != 1 {
		t.Fatal(r)
	}
}

func TestPixelReportAnimationAndGeometry(t *testing.T) {
	a := image.NewGray(image.Rect(0, 0, 3, 2))
	b := image.NewGray(a.Bounds())
	b.Pix[3] = 11
	src := &p.Image{Image: a, Frames: []p.AnimationFrame{{Image: a}, {Image: b}}}
	dst := &p.Image{Image: a, Frames: []p.AnimationFrame{{Image: a}, {Image: a}}}
	r, err := p.ComparePixels(t.Context(), src, dst)
	if err != nil || r.ComparedPixels != 12 || r.ChangedPixels != 1 || r.FirstChangedFrame == nil || *r.FirstChangedFrame != 1 {
		t.Fatal(r, err)
	}
	data, err := p.EncodeBytes(src, "png", nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err = p.CompareEncodedPixels(t.Context(), src, "png", data, p.DecodeLimits{})
	if err != nil || r.Status != p.PixelsChanged || r.Output.Frames != 1 || r.Source.Frames != 2 || r.ChangedPixels != 0 {
		t.Fatal(r, err)
	}
	if summary := r.String(); !strings.Contains(summary, "Frame count decreased from 2 to 1") || !strings.Contains(summary, "All 6 compared pixels match") {
		t.Fatal(summary)
	}
	dst = &p.Image{Image: image.NewGray(image.Rect(0, 0, 1, 1))}
	r, err = p.ComparePixels(t.Context(), src, dst)
	if err != nil || r.Status != p.PixelsChanged || r.ComparedPixels != 0 || r.GeometryChanges != 1 {
		t.Fatal(r, err)
	}
}

func TestPixelReportReadbackFailures(t *testing.T) {
	img := &p.Image{Image: image.NewGray(image.Rect(0, 0, 2, 1))}
	data, err := p.EncodeBytes(img, "png", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		format string
		data   []byte
		l      p.DecodeLimits
	}{
		{"png", data, p.DecodeLimits{MaxPixels: 1}}, {"jpeg", data, p.DecodeLimits{}}, {"png", data[:12], p.DecodeLimits{}}, {"missing", data, p.DecodeLimits{}},
	} {
		r, err := p.CompareEncodedPixels(t.Context(), img, tc.format, tc.data, tc.l)
		if err != nil || r.Status != p.PixelsUnverified || r.Reason == "" {
			t.Fatal(r, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := p.CompareEncodedPixels(ctx, img, "png", data, p.DecodeLimits{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

type linearSample struct {
	*image.NRGBA
	red float32
}

func (s linearSample) PremultipliedRGBAFloat32At(x, y int) (float32, float32, float32, float32) {
	return s.red, 0, 0, 1
}
func TestPixelReportLinearSamples(t *testing.T) {
	a := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	src := &p.Image{Image: linearSample{a, 2}}
	dst := &p.Image{Image: linearSample{a, 3}}
	r, err := p.ComparePixels(t.Context(), src, dst)
	if err != nil || r.Status != p.PixelsChanged || r.FloatChanges != 1 || r.ChangedPixels != 1 {
		t.Fatal(r, err)
	}
	r, err = p.ComparePixels(t.Context(), src, &p.Image{Image: a})
	if err != nil || r.Status == p.PixelsIdentical || r.Reason == "" {
		t.Fatal(r, err)
	}
}

func TestPixelReportBundledExports(t *testing.T) {
	for _, format := range p.RegisteredExportFormats() {
		t.Run(format, func(t *testing.T) {
			w, h := 16, 16
			switch format {
			case "artstudio", "koala", "doodle":
				w, h = 320, 200
			}
			pixels := image.NewNRGBA(image.Rect(0, 0, w, h))
			for y := range h {
				for x := range w {
					c := uint8((x/2 + y) % 2 * 255)
					pixels.SetNRGBA(x, y, color.NRGBA{R: c, G: c, B: c, A: 255})
				}
			}
			img := &p.Image{Image: pixels}
			data, err := p.EncodeBytes(img, format, nil)
			if err != nil {
				t.Fatal(err)
			}
			r, err := p.CompareEncodedPixels(t.Context(), img, format, data, p.DecodeLimits{})
			if format == "ico" || format == "icns" {
				// Both defaults add larger resolutions. Compare the primary raster only.
				if err != nil || r.Status != p.PixelsChanged || r.GeometryChanges != 1 || r.ComparedPixels != 0 || r.Output.Width <= w {
					t.Fatal(r, err)
				}
				return
			}
			if err != nil || r.Output.Frames == 0 || r.ComparedPixels != uint64(w*h) {
				t.Fatal(r, err)
			}
		})
	}
}

func TestPixelReportPaletteQuantization(t *testing.T) {
	pixels := image.NewNRGBA(image.Rect(0, 0, 512, 1))
	for x := range 512 {
		pixels.SetNRGBA(x, 0, color.NRGBA{R: byte(x), G: byte(x>>8) * 255, A: 255})
	}
	src := &p.Image{Image: pixels}
	data, err := p.EncodeBytes(src, "gif", nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.CompareEncodedPixels(t.Context(), src, "gif", data, p.DecodeLimits{})
	if err != nil || r.Status != p.PixelsChanged || !r.Output.Indexed || r.Output.PaletteSize != 256 || r.ColorChanges < 256 || r.AlphaChanges != 0 {
		t.Fatal(r, err)
	}
}

func TestPixelReportRejectsEmptyRaster(t *testing.T) {
	empty := &p.Image{Image: image.NewGray(image.Rectangle{})}
	if _, err := p.ComparePixels(t.Context(), empty, empty); err == nil {
		t.Fatal("empty rasters reported as identical")
	}
}

func TestPixelReportGIFCroppedOutput(t *testing.T) {
	a := image.NewGray(image.Rect(0, 0, 9, 7))
	b := image.NewGray(a.Rect)
	b.SetGray(1, 2, color.Gray{Y: 255})
	src := &p.Image{Format: "png", Image: a, Frames: []p.AnimationFrame{{Image: a, Delay: 1}, {Image: b, Delay: 2}}}
	data, err := p.EncodeGIF(src)
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.CompareEncodedPixels(t.Context(), src, "gif", data, p.DecodeLimits{})
	if err != nil || r.Status != p.PixelsIdentical || r.ComparedPixels != 126 || r.GeometryChanges != 0 {
		t.Fatal(r, err)
	}
	b.SetGray(0, 0, color.Gray{Y: 255})
	r, err = p.CompareEncodedPixels(t.Context(), src, "gif", data, p.DecodeLimits{})
	if err != nil || r.Status != p.PixelsChanged || r.ChangedPixels != 1 || r.FirstChangedFrame == nil || *r.FirstChangedFrame != 1 {
		t.Fatal(r, err)
	}
}
