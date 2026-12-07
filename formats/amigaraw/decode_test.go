package amigaraw

import (
	"bytes"
	"context"
	"image/color"
	"slices"
	"testing"
)

type referenceOptions struct {
	Width, Height int
	ModeID        string
	Palette       []struct {
		R, G, B int
		A       *int
	}
	AmigaPlanar struct {
		Layout string
		Planes int
		Mask   bool
	}
	DisplayProfile struct {
		Hardware, VideoStandard string
		Interlaced              bool
	}
}

func (r referenceOptions) options() Options {
	p := make([]color.NRGBA, len(r.Palette))
	for i, c := range r.Palette {
		a := 255
		if c.A != nil {
			a = *c.A
		}
		p[i] = color.NRGBA{R: byte(c.R), G: byte(c.G), B: byte(c.B), A: byte(a)}
	}
	return Options{Width: r.Width, Height: r.Height, ModeID: r.ModeID, Palette: p, Planes: r.AmigaPlanar.Planes, Layout: r.AmigaPlanar.Layout, Mask: r.AmigaPlanar.Mask, VideoStandard: r.DisplayProfile.VideoStandard, Interlaced: r.DisplayProfile.Interlaced}
}
func TestDecodeActualTSReference(t *testing.T) {
	var fixture struct {
		Cases []struct {
			Name    string
			Data    []byte
			Options referenceOptions
			Indices []byte
			RGBA    []byte
			Palette []struct {
				R, G, B int
				A       *int
			}
			Aspect    struct{ Numerator, Denominator int }
			ErrorCode string
		}
	}
	loadReference(t, "ts-amiga-raw.json", &fixture)
	if len(fixture.Cases) < 350 {
		t.Fatal("fixture incomplete")
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			o := c.Options.options()
			d, e := DecodeContext(context.Background(), c.Data, o)
			if c.ErrorCode != "" {
				if e == nil || d != nil {
					t.Fatal("invalid reference accepted")
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(d.Indices, c.Indices) || !bytes.Equal(d.Pixels.Pix, c.RGBA) {
				t.Error("indices/hidden RGB/alpha differ from executed TS")
			}
			if d.Header.AspectX != c.Aspect.Numerator || d.Header.AspectY != c.Aspect.Denominator {
				t.Error("PAL/NTSC/interlace aspect", d.Header)
			}
			expected := referenceOptions{Palette: c.Palette}.options().Palette
			if !slices.Equal(d.Palette, expected) {
				t.Error("palette order/duplicates/halfbrite alpha")
			}
			// Input and options are caller owned, outputs must be independent.
			if len(d.Indices) > 0 {
				d.Indices[0] ^= 255
			}
			if len(d.Palette) > 0 {
				d.Palette[0].R ^= 255
			}
			again, e := DecodeContext(context.Background(), c.Data, o)
			if e != nil || !bytes.Equal(again.Pixels.Pix, c.RGBA) {
				t.Error("result aliases supplied state", e)
			}
		})
	}
}
func TestDecodeRejectsUnsafeOptionsAndCancellation(t *testing.T) {
	good := Options{Width: 1, Height: 1, ModeID: "ocs-indexed", Palette: []color.NRGBA{{A: 255}}}
	for _, change := range []func(*Options){func(o *Options) { o.Width = 0 }, func(o *Options) { o.Width = 16385 }, func(o *Options) { o.Width = 16384; o.Height = 16384 }, func(o *Options) { o.Planes = -1 }, func(o *Options) { o.Planes = 9 }, func(o *Options) { o.ModeID = "ocs-ham6" }, func(o *Options) { o.ModeID = "aga-ham8" }, func(o *Options) { o.Layout = "bad" }, func(o *Options) { o.VideoStandard = "bad" }, func(o *Options) { o.Palette = nil }, func(o *Options) { o.Palette = make([]color.NRGBA, 257) }} {
		o := good
		change(&o)
		if d, e := DecodeContext(context.Background(), []byte{0, 0}, o); e == nil || d != nil {
			t.Errorf("invalid accepted %+v", o)
		}
	}
	if _, e := Inspect(64<<20+1, good); e == nil {
		t.Error("encoded input limit bypassed")
	}
	if _, e := Inspect(-1, good); e == nil {
		t.Error("negative length accepted")
	}
	if d, e := DecodeContext(nil, []byte{0, 0}, good); e == nil || d != nil {
		t.Error("nil context accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if d, e := DecodeContext(ctx, []byte{0, 0}, good); e != context.Canceled || d != nil {
		t.Error("canceled accepted", e)
	}
	if d, e := DecodeContext(context.Background(), []byte{0}, good); e == nil || d != nil {
		t.Error("short row accepted")
	}
	d, e := DecodeContext(context.Background(), []byte{0, 0, 7}, good)
	if e != nil || d.Header.ConsumedBytes != 2 || len(d.Warnings) == 0 {
		t.Error("trailing bytes not disclosed", e)
	}
}
