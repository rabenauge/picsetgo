package c64raw

import (
	"bytes"
	"context"
	"encoding/json"
	"image/color"
	"slices"
	"testing"
)

type referenceColor struct {
	R, G, B int
	A       *int
}

func referencePalette(p []referenceColor) []color.NRGBA {
	if p == nil {
		return nil
	}
	out := make([]color.NRGBA, len(p))
	for i, c := range p {
		a := 255
		if c.A != nil {
			a = *c.A
		}
		out[i] = color.NRGBA{R: byte(c.R), G: byte(c.G), B: byte(c.B), A: byte(a)}
	}
	return out
}
func TestDecodeActualTSReference(t *testing.T) {
	var fixture struct {
		Cases []struct {
			Name    string
			Data    []byte
			Options struct {
				ModeID         string
				Palette        []referenceColor
				Components     map[string][]byte
				DisplayProfile struct{ VideoStandard string }
			}
			Width, Height, GlyphCount int
			Kind                      string
			Indices, RGBA             []byte
			Palette                   []referenceColor
			Aspect                    struct{ Numerator, Denominator int }
			Warnings                  []json.RawMessage
			ErrorCode                 string
		}
	}
	loadReference(t, "cases.json", &fixture)
	if len(fixture.Cases) != 168 {
		t.Fatal("incomplete fixture")
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			o := Options{ModeID: c.Options.ModeID, Palette: referencePalette(c.Options.Palette), Components: c.Options.Components, VideoStandard: c.Options.DisplayProfile.VideoStandard}
			d, e := DecodeContext(context.Background(), c.Data, o)
			if c.ErrorCode != "" {
				if e == nil || d != nil {
					t.Fatal("accepted reference error")
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			h := d.Header
			if h.Width != c.Width || h.Height != c.Height || h.Kind != c.Kind || h.GlyphCount != c.GlyphCount || h.AspectX != c.Aspect.Numerator || h.AspectY != c.Aspect.Denominator {
				t.Error("wrong geometry/kind/aspect", h)
			}
			if !bytes.Equal(d.Pixels.Pix, c.RGBA) || c.Indices != nil && !bytes.Equal(d.Indices, c.Indices) {
				t.Error("actual TS pixels/indices differ")
			}
			if !slices.Equal(d.Palette, referencePalette(c.Palette)) || len(d.Warnings) != len(c.Warnings) {
				t.Error("palette/assumed profile differs")
			}
			d.Pixels.Pix[0] ^= 255
			d.Indices[0] ^= 255
			d.Palette[0].R ^= 255
			again, e := DecodeContext(context.Background(), c.Data, o)
			if e != nil || !bytes.Equal(again.Pixels.Pix, c.RGBA) {
				t.Error("output aliases source/options", e)
			}
		})
	}
}
func TestDecodeLiteralCharacterAndBitmapCodes(t *testing.T) {
	charset := make([]byte, 513)
	charset[0] = 0x1b
	charset[512] = 0x80
	o := Options{ModeID: "multicolor-char", Components: map[string][]byte{"screen": {0}, "colorRam": {0xfd}, "background": {4}, "backgrounds": {2, 3}}}
	d, e := DecodeContext(context.Background(), charset, o)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(d.Indices[:4], []byte{4, 2, 3, 5}) {
		t.Error("MC registers/foreground mask", d.Indices[:4])
	}
	charset[0] = 0x81
	o = Options{ModeID: "extended-background-char", Components: map[string][]byte{"screen": {0x40}, "colorRam": {0xab}, "backgrounds": {2, 3, 4, 5}}}
	d, e = DecodeContext(context.Background(), charset, o)
	if e != nil {
		t.Fatal(e)
	}
	if d.Indices[0] != 11 || d.Indices[1] != 3 || d.Indices[7] != 11 || d.Indices[8] != 0 {
		t.Error("ECM glyph/background/default cells", d.Indices[:9])
	}
	o = Options{ModeID: "standard-char", Components: map[string][]byte{"screen": {64}}}
	d, e = DecodeContext(context.Background(), charset, o)
	if e != nil {
		t.Fatal(e)
	}
	if d.Header.GlyphCount != 64 || d.Indices[0] != 1 || d.Indices[1] != 0 {
		t.Error("partial glyph bytes incorrectly dropped")
	}
	for _, screen := range []map[string][]byte{nil, {"screen": {}}} {
		o = Options{ModeID: "standard-char", Components: screen}
		d, e = DecodeContext(context.Background(), charset, o)
		if e != nil {
			t.Fatal(e)
		}
		want := 128
		if screen != nil {
			want = 320
		}
		if d.Header.Width != want {
			t.Error("empty present screen confused with absent")
		}
	}
	bitmap := make([]byte, 8000)
	bitmap[0] = 0x1b
	screen := make([]byte, 1000)
	screen[0] = 0x25
	ram := make([]byte, 1000)
	ram[0] = 0xfe
	o = Options{ModeID: "multicolor-bitmap", Components: map[string][]byte{"screen": screen, "colorRam": ram, "background": {0xf4}, "border": {0xfe}}}
	d, e = DecodeContext(context.Background(), bitmap, o)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(d.Indices[:4], []byte{4, 2, 5, 14}) || !d.Header.HasBorder || d.Header.BorderColorCode != 14 {
		t.Error("bitmap palette roles/border")
	}
}
func TestDecodeBoundsCancellationAndDefaults(t *testing.T) {
	data := make([]byte, 512)
	good := Options{ModeID: "standard-char"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if d, e := DecodeContext(ctx, data, good); e != context.Canceled || d != nil {
		t.Error("canceled accepted")
	}
	if d, e := DecodeContext(nil, data, good); e == nil || d != nil {
		t.Error("nil context accepted")
	}
	for _, o := range []Options{{ModeID: "bad"}, {ModeID: "standard-char", VideoStandard: "bad"}, {ModeID: "standard-char", Palette: []color.NRGBA{}}, {ModeID: "standard-char", Palette: make([]color.NRGBA, 257)}, {ModeID: "standard-char", Components: map[string][]byte{"unknown": {1}}}} {
		if d, e := DecodeContext(context.Background(), data, o); e == nil || d != nil {
			t.Error("invalid options accepted", o)
		}
	}
	for _, n := range []int{-1, 64<<20 + 1} {
		if _, e := Inspect(n, good); e == nil {
			t.Error("unbounded input accepted")
		}
	}
	p := DefaultPalette()
	p[0].R = 99
	if DefaultPalette()[0] != (color.NRGBA{A: 255}) {
		t.Error("global mutable palette exposed")
	}
}
