package all_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
	"github.com/rabenauge/picsetgo/formats/webp"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/decoded"
)

func TestAnimationExportGIF(t *testing.T) {
	for _, name := range []string{"disposal-transparent", "disposal-opaque"} {
		data, err := os.ReadFile("../../testimgs/gif/" + name + ".gif")
		if err != nil {
			t.Fatal(err)
		}
		src, err := picsetgo.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		c, err := picsetgo.OpenCollectionBytes(data)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		r, err := all.NewRegistry()
		if err != nil {
			t.Fatal(err)
		}
		ctx := context.Background()
		m, err := r.Read(ctx, "gif", bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"apng", "webp"} {
			t.Run(name+"/"+key, func(t *testing.T) {
				out, plan, err := decoded.EncodeBytes(ctx, r, src, key, decoded.EncodeOptions{Source: m, Transfer: metadata.ConversionOptions{Policy: metadata.PolicyPreserve}, Encode: &picsetgo.EncodeOptions{Animation: picsetgo.AnimationAllFrames}})
				if err != nil || len(plan.Warnings) > 0 {
					t.Fatal(err, plan.Warnings)
				}
				got, err := picsetgo.DecodeAnimation(out, picsetgo.DecodeLimits{})
				if err != nil {
					t.Fatal(err)
				}
				if key == "webp" {
					preview, err := picsetgo.DecodePreviewBytes(ctx, out, picsetgo.PreviewOptions{MaxDecodedBytes: got.Bounds().Dx() * got.Bounds().Dy() * 8})
					if err != nil || len(preview.Frames) != 0 {
						t.Fatal("bounded animation preview", err)
					}
				}
				if len(got.Frames) != c.Len() {
					t.Fatal(len(got.Frames))
				}
				for i, f := range got.Frames {
					want, err := c.Decode(i)
					if err != nil {
						t.Fatal(err)
					}
					p, err := picsetgo.ComparePixels(ctx, want, &picsetgo.Image{Image: f.Image})
					if err != nil || p.Status != picsetgo.PixelsIdentical || f.Delay != src.Frames[i].Delay {
						t.Fatalf("frame %d: %v %v", i, p, err)
					}
				}
				report, err := picsetgo.CompareEncodedPixels(ctx, src, key, out, picsetgo.DecodeLimits{})
				if err != nil || report.Status != picsetgo.PixelsIdentical {
					t.Fatal(report, err)
				}
				if _, err := picsetgo.DecodeAnimation(out, picsetgo.DecodeLimits{MaxDecodedBytes: got.Bounds().Dx() * got.Bounds().Dy() * 4}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestAnimationPrecision(t *testing.T) {
	a, b := image.NewNRGBA64(image.Rect(0, 0, 3, 2)), image.NewNRGBA64(image.Rect(0, 0, 3, 2))
	for i := range a.Pix {
		a.Pix[i] = 255
	}
	b.SetNRGBA64(1, 1, color.NRGBA64{R: 0x1234, G: 0x5678, B: 0xabcd, A: 0x1111})
	b.SetNRGBA64(0, 0, color.NRGBA64{R: 0x1122})
	src := &picsetgo.Image{Image: a, Frames: []picsetgo.AnimationFrame{{Image: a, Delay: 1}, {Image: b, Delay: 3}}, Meta: map[string]any{"ratesJiffies": []uint32{1, 2}}, Format: "ani"}
	out, err := picsetgo.EncodeBytes(src, "apng", nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err := picsetgo.CompareEncodedPixels(context.Background(), src, "apng", out, picsetgo.DecodeLimits{})
	if err != nil || p.Status != picsetgo.PixelsIdentical {
		t.Fatal(p, err)
	}
	c, err := picsetgo.OpenCollectionBytes(out)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if e := c.Entries()[0]; e.Ticks != 1 || e.TimeBase != 60 {
		t.Fatal(e)
	}
	img, err := picsetgo.DecodeAnimation(out, picsetgo.DecodeLimits{})
	if err != nil {
		t.Fatal(err)
	}
	for _, options := range []webp.EncodeOptions{{}, {LowMemory: true}, {Fast: true}, {Quality: 80}} {
		data, err := picsetgo.EncodeBytes(img, "webp", &picsetgo.EncodeOptions{FormatOptions: &options})
		if err != nil {
			t.Fatal(err)
		}
		c, err := picsetgo.OpenCollectionBytes(data)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if e := c.Entries(); len(e) != 2 || e[0].Ticks != 17 || e[1].Ticks != 33 {
			t.Fatal(e)
		}
		frame, err := c.Decode(1)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, alpha := frame.At(1, 1).RGBA(); alpha != 0x1111 {
			t.Fatal(alpha)
		}
	}
}

func TestAnimationPosterAndPartialFrames(t *testing.T) {
	for _, key := range []string{"png", "webp", "poster"} {
		data := animationFixture(t, key)
		img, err := picsetgo.DecodeAnimation(data, picsetgo.DecodeLimits{})
		if err != nil {
			t.Fatal(key, err)
		}
		c, err := picsetgo.OpenCollectionBytes(data)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		i := 0
		for _, entry := range c.Entries() {
			if entry.Kind != picsetgo.EntryFrame {
				continue
			}
			want, err := c.Decode(entry.Index)
			if err != nil {
				t.Fatal(err)
			}
			if i >= len(img.Frames) {
				t.Fatal("missing frame", i)
			}
			report, err := picsetgo.ComparePixels(context.Background(), want, &picsetgo.Image{Image: img.Frames[i].Image})
			if err != nil || report.Status != picsetgo.PixelsIdentical {
				t.Fatal(key, i, report, err)
			}
			i++
		}
		if i != len(img.Frames) {
			t.Fatal("poster became a playback frame")
		}
	}
}

func TestAnimationRejectsInvalidInput(t *testing.T) {
	pix := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img := &picsetgo.Image{Image: pix, Frames: []picsetgo.AnimationFrame{{Image: pix}, {Image: pix}}}
	for _, format := range []string{"apng", "webp"} {
		for _, bad := range []picsetgo.AnimationFrame{{}, {Image: pix, Delay: -1}, {Image: image.NewNRGBA(image.Rect(0, 0, 2, 1))}} {
			img.Frames[1] = bad
			if b, err := picsetgo.EncodeBytes(img, format, nil); err == nil || b != nil {
				t.Fatalf("%s accepted %+v", format, bad)
			}
		}
		img.Frames[1] = picsetgo.AnimationFrame{Image: pix}
		img.Meta = map[string]any{"plays": ^uint32(0)}
		if _, err := picsetgo.EncodeBytes(img, format, nil); err == nil {
			t.Fatal("wrapped play count", format)
		}
		img.Meta = nil
	}
}

func TestAnimationStraightRGBA(t *testing.T) {
	// Large enough to split the uncompressed PNG frame over several chunks.
	a := image.NewNRGBA(image.Rect(0, 0, 131, 90))
	b := image.NewNRGBA(a.Bounds())
	for i := range a.Pix {
		a.Pix[i] = byte(i * 13)
		b.Pix[i] = byte(i * 47)
	}
	b.SetNRGBA(1, 1, color.NRGBA{R: 50, G: 100, B: 200, A: 0})
	src := &picsetgo.Image{
		Image: a, Frames: []picsetgo.AnimationFrame{{Image: a}, {Image: b}},
		Meta: map[string]any{"plays": uint32(5), "frameTiming": []picsetgo.FrameTiming{{Ticks: 0, TimeBase: 1000}, {Ticks: 7, TimeBase: 1000}}},
	}
	for _, format := range []string{"apng", "webp"} {
		opts := &picsetgo.EncodeOptions{}
		if format == "apng" {
			opts.FormatOptions = &picsetgo.PNGOptions{CompressionLevel: png.NoCompression}
		}
		data, err := picsetgo.EncodeBytes(src, format, opts)
		if err != nil {
			t.Fatal(err)
		}
		report, err := picsetgo.CompareEncodedPixels(t.Context(), src, format, data, picsetgo.DecodeLimits{})
		if err != nil || report.Status != picsetgo.PixelsIdentical {
			t.Fatal(format, report, err)
		}
		img, err := picsetgo.DecodeAnimation(data, picsetgo.DecodeLimits{})
		if err != nil {
			t.Fatal(err)
		}
		m, err := decoded.FromImage(img)
		if err != nil || m.Animation == nil || m.Animation.LoopCount == nil || *m.Animation.LoopCount != 5 || m.Animation.FrameDurations[0] != 0 || m.Animation.FrameDurations[1] != 7 {
			t.Fatal(m, err)
		}
	}
}

func TestAnimationChangedRegions(t *testing.T) {
	reg, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		format    string
		low, wide bool
	}{
		{format: "apng"}, {format: "apng", wide: true}, {format: "webp"}, {format: "webp", low: true},
	} {
		src := &picsetgo.Image{Meta: map[string]any{"plays": uint32(3)}}
		for i := range 5 {
			r := image.Rect(-2+i, 7, 17+i, 20)
			// Different origins, padded strides, transparent erasure, a change
			// under zero alpha, an exact repeat and a final edge pixel.
			var pixels image.Image
			if tc.wide {
				p := image.NewNRGBA64(r.Inset(-2)).SubImage(r).(*image.NRGBA64)
				c := color.NRGBA64{R: 0x1234, A: 65535}
				if i >= 1 {
					c.A = 0
				}
				if i >= 2 {
					c.R++
				}
				p.SetNRGBA64(r.Min.X+5, r.Min.Y+3, c)
				if i == 4 {
					p.SetNRGBA64(r.Max.X-1, r.Max.Y-1, color.NRGBA64{B: 0x1234, A: 0x8081})
				}
				pixels = p
			} else {
				p := image.NewNRGBA(r.Inset(-2)).SubImage(r).(*image.NRGBA)
				c := color.NRGBA{R: 34, A: 255}
				if i >= 1 {
					c.A = 0
				}
				if i >= 2 {
					c.R++
				}
				p.SetNRGBA(r.Min.X+5, r.Min.Y+3, c)
				if i == 4 {
					p.SetNRGBA(r.Max.X-1, r.Max.Y-1, color.NRGBA{B: 34, A: 128})
				}
				pixels = p
			}
			src.Frames = append(src.Frames, picsetgo.AnimationFrame{Image: pixels, Delay: i + 1})
		}
		src.Image = src.Frames[0].Image
		opts := &picsetgo.EncodeOptions{}
		if tc.low {
			opts.FormatOptions = &webp.EncodeOptions{LowMemory: true}
		}
		out, err := picsetgo.EncodeBytes(src, tc.format, opts)
		if err != nil {
			t.Fatal(tc, err)
		}
		gotFrames, err := picsetgo.DecodeAnimation(out, picsetgo.DecodeLimits{})
		if err != nil || len(gotFrames.Frames) != len(src.Frames) {
			t.Fatal(tc, err)
		}
		for i, frame := range src.Frames {
			report, err := picsetgo.ComparePixels(t.Context(), &picsetgo.Image{Image: frame.Image}, &picsetgo.Image{Image: gotFrames.Frames[i].Image})
			if err != nil || report.Status != picsetgo.PixelsIdentical {
				t.Fatal(tc, i, report, err)
			}
		}
		key := tc.format
		if key == "apng" {
			key = "png"
		}
		m, err := reg.Read(t.Context(), key, bytes.NewReader(out))
		if err != nil {
			t.Fatal(err)
		}
		a := m.Animation
		if a == nil || a.FrameCount != 5 || *a.LoopCount != 3 {
			t.Fatal(tc, a)
		}
		for i, f := range a.FrameMetadata {
			o := a.FrameOffsets[i]
			got := image.Rect(o.X, o.Y, o.X+f.Width, o.Y+f.Height)
			want := image.Rect(5, 3, 6, 4)
			switch i {
			case 0:
				want = image.Rect(0, 0, 19, 13)
			case 3:
				want = image.Rect(0, 0, 1, 1)
			case 4:
				want = image.Rect(18, 12, 19, 13)
			}
			if key == "webp" {
				want.Min.X &^= 1
				want.Min.Y &^= 1
			}
			if got != want || a.FrameDurations[i] != float64(10*(i+1)) {
				t.Errorf("%+v frame %d got %v at %v ms, want %v", tc, i, got, a.FrameDurations[i], want)
			}
		}
	}
}

func TestLossyWebPRepeatedFrame(t *testing.T) {
	a := image.NewNRGBA(image.Rect(0, 0, 32, 28))
	for i := range a.Pix {
		a.Pix[i] = byte(i * 29)
	}
	b := image.NewNRGBA(a.Rect)
	copy(b.Pix, a.Pix)
	b.SetNRGBA(7, 13, color.NRGBA{G: 255, A: 80})
	src := &picsetgo.Image{Image: a, Frames: []picsetgo.AnimationFrame{{Image: a}, {Image: b}, {Image: b}}}
	data, err := picsetgo.EncodeBytes(src, "webp", &picsetgo.EncodeOptions{FormatOptions: &webp.EncodeOptions{Quality: 80}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := picsetgo.DecodeAnimation(data, picsetgo.DecodeLimits{})
	if err != nil || len(got.Frames) != 3 {
		t.Fatal(err)
	}
	prev := got.Frames[1].Image.(*image.NRGBA)
	last := got.Frames[2].Image.(*image.NRGBA)
	if !bytes.Equal(prev.Pix, last.Pix) {
		t.Error("repeated frame changed")
	}
	if prev.NRGBAAt(7, 13).A != 80 || prev.NRGBAAt(3, 3) != got.Frames[0].Image.(*image.NRGBA).NRGBAAt(3, 3) {
		t.Error("wrong lossy patch")
	}
}

func TestAPNGPaletteChanges(t *testing.T) {
	// Equal index data can display different colors when the palette changes.
	frames := make([]picsetgo.AnimationFrame, 2)
	for i := range frames {
		p := image.NewPaletted(image.Rect(0, 0, 9, 7), color.Palette{
			color.RGBA{A: 255}, nil, color.NRGBA{R: byte(i + 1), G: 77, A: 0},
		})
		p.SetColorIndex(3, 4, 2)
		frames[i] = picsetgo.AnimationFrame{Image: p, Delay: 5}
	}
	src := &picsetgo.Image{Image: frames[0].Image, Frames: frames}
	data, err := picsetgo.EncodeBytes(src, "apng", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := picsetgo.DecodeAnimation(data, picsetgo.DecodeLimits{})
	if err != nil || len(got.Frames) != 2 {
		t.Fatal(err)
	}
	for i, frame := range got.Frames {
		if frame.Image.At(3, 4) != frames[i].Image.At(3, 4) {
			t.Fatalf("frame %d got %#v, want %#v", i, frame.Image.At(3, 4), frames[i].Image.At(3, 4))
		}
	}
}
