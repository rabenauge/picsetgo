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
	for _, options := range []webp.EncodeOptions{{}, {LowMemory: true}, {Quality: 80}} {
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
