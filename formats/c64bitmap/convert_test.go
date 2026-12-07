package c64bitmap

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"io"
	"testing"

	"github.com/rabenauge/picsetgo/formats/c64raw"
)

type wireColor struct{ R, G, B uint8 }

func colors(input []wireColor) []color.NRGBA {
	out := make([]color.NRGBA, len(input))
	for i, c := range input {
		out[i] = color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255}
	}
	return out
}

type referenceCase struct {
	Name, Mode  string
	SourceRGBA  []byte
	Palette     []wireColor
	Assignments []struct {
		SourceColor wireColor
		ColorCode   uint8
		Pinned      bool
	}
	Border        *uint8
	Width, Height int
	Expected      struct {
		Width, Height int
		Indices, RGBA []byte
		Components    map[string][]byte
		Palette       []wireColor
	}
	Encoded []struct {
		Format              string
		Data, Indices, RGBA []byte
		ChangedPixels       int
	}
}

func fixture(t *testing.T) ([]referenceCase, []referenceCase) {
	t.Helper()
	var j struct {
		Cases, ErrorCases  []referenceCase
		BackingComparisons int
	}
	loadReference(t, "cases.json", &j)
	if len(j.Cases) != 48 || len(j.ErrorCases) != 8 || j.BackingComparisons != 56 {
		t.Fatal("incomplete actual/backing native bitmap reference")
	}
	return j.Cases, j.ErrorCases
}
func options(c referenceCase) Options {
	o := Options{Mode: c.Mode, Palette: colors(c.Palette), Border: c.Border}
	for _, a := range c.Assignments {
		o.Assignments = append(o.Assignments, SourceCode{SourceColor: color.NRGBA{R: a.SourceColor.R, G: a.SourceColor.G, B: a.SourceColor.B, A: 255}, ColorCode: a.ColorCode, Pinned: a.Pinned})
	}
	return o
}
func decode(t *testing.T, data []byte, r Raster, format string, side Components) *c64raw.Decoded {
	t.Helper()
	bitmap, screen, ram, bg := data, side.Screen, side.ColorRAM, side.Background
	switch format {
	case "c64.koala":
		if len(data) != 10003 || !bytes.Equal(data[:2], []byte{0, 0x60}) {
			t.Fatal("invalid Koala framing")
		}
		bitmap, screen, ram, bg = data[2:8002], data[8002:9002], data[9002:10002], data[10002]
	case "c64.art-studio":
		if len(data) != 9009 || !bytes.Equal(data[:2], []byte{0, 0x20}) {
			t.Fatal("invalid ArtStudio framing")
		}
		bitmap, screen = data[2:8002], data[8002:9002]
	case "c64.doodle":
		if len(data) != 9218 || !bytes.Equal(data[:2], []byte{0, 0x5c}) {
			t.Fatal("invalid Doodle framing")
		}
		bitmap, screen = data[1026:9026], data[2:1002]
	case "c64.raw":
		if len(data) != 8000 {
			t.Fatal("invalid RAW primary size")
		}
	default:
		t.Fatal("unknown format", format)
	}
	parts := map[string][]byte{"screen": screen}
	if r.Mode == "multicolor-bitmap" {
		parts["colorRam"] = ram
		parts["background"] = []byte{bg}
	}
	d, e := c64raw.DecodeContext(context.Background(), bitmap, c64raw.Options{ModeID: r.Mode, Palette: r.Palette, Components: parts})
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func TestC64BitmapActualConversionAndEncoding(t *testing.T) {
	cases, _ := fixture(t)
	defects := 0
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			w, h := c.Expected.Width, c.Expected.Height
			source := &image.NRGBA{Pix: bytes.Clone(c.SourceRGBA), Stride: w * 4, Rect: image.Rect(2, 3, 2+w, 3+h)}
			r, e := ConvertContext(context.Background(), source, options(c))
			if e != nil {
				t.Fatal(e)
			}
			if r.Width != w || r.Height != h || r.Mode != c.Mode || !bytes.Equal(r.Indices, c.Expected.Indices) {
				t.Fatal("actual converted code identity differs", r.Width, r.Height, r.Mode)
			}
			if e = ValidateContext(context.Background(), r); e != nil {
				t.Fatal(e)
			}
			side, e := ComponentsContext(context.Background(), r)
			if e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(side.Bitmap, c.Expected.Components["bitmap"]) || !bytes.Equal(side.Screen, c.Expected.Components["screen"]) || !bytes.Equal(side.ColorRAM, c.Expected.Components["colorRam"]) {
				t.Error("actual prepared native cell components differ")
			}
			if c.Mode == "multicolor-bitmap" && side.Background != c.Expected.Components["background"][0] {
				t.Error("prepared global background changed")
			}
			if !bytes.Equal(side.Border, c.Expected.Components["border"]) {
				t.Error("independent border metadata changed")
			}
			for _, enc := range c.Encoded {
				if enc.ChangedPixels > 0 {
					defects++
				}
				var output bytes.Buffer
				if e = EncodeContext(context.Background(), &output, r, enc.Format); e != nil {
					t.Fatal(e)
				}
				decoded := decode(t, output.Bytes(), r, enc.Format, side)
				// The Original's second Koala encode changes preview pixels in eight
				// cases. Preserve the actual conversion result and its native codes.
				if !bytes.Equal(decoded.Indices, c.Expected.Indices) || !bytes.Equal(decoded.Pixels.Pix, c.Expected.RGBA) {
					t.Errorf("encoded %s changed converted code/pixel identity", enc.Format)
				}
			}
			if !bytes.Equal(source.Pix, c.SourceRGBA) {
				t.Error("source pixels mutated")
			}
			first := side.Bitmap[0]
			side.Bitmap[0] ^= 255
			again, e := ComponentsContext(context.Background(), r)
			if e != nil || again.Bitmap[0] != first {
				t.Error("returned components borrowed mutable packing", e)
			}
		})
	}
	if defects != 8 {
		t.Error("actual Original double-encode defect evidence missing", defects)
	}
}

type canceledSource struct {
	*image.NRGBA
	cancel context.CancelFunc
	reads  int
}

func (s *canceledSource) NRGBAAt(x, y int) color.NRGBA {
	s.reads++
	if s.reads == 8 {
		s.cancel()
	}
	return s.NRGBA.NRGBAAt(x, y)
}

type shortWriter struct{ err error }

func (w shortWriter) Write([]byte) (int, error) { return 0, w.err }
func TestC64BitmapPinsAndBounds(t *testing.T) {
	_, bad := fixture(t)
	for _, c := range bad {
		t.Run(c.Name, func(t *testing.T) {
			w, h := c.Width, c.Height
			if w == 0 {
				w = 320
				if c.Mode == "multicolor-bitmap" {
					w = 160
				}
				h = 200
			}
			s := &image.NRGBA{Pix: c.SourceRGBA, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
			if _, e := ConvertContext(context.Background(), s, options(c)); e == nil {
				t.Fatal("actual conversion rejection lost")
			}
		})
	}
	s := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	for i := 3; i < len(s.Pix); i += 4 {
		s.Pix[i] = 255
	}
	for _, source := range []image.Image{nil, (*image.NRGBA)(nil), &image.NRGBA{Rect: image.Rect(0, 0, mathMaxInt(), 200)}} {
		if _, e := ConvertContext(context.Background(), source, Options{Mode: "hires-bitmap"}); e == nil {
			t.Error("invalid source accepted")
		}
	}
	precise := image.NewNRGBA64(image.Rect(0, 0, 320, 200))
	precise.SetNRGBA64(0, 0, color.NRGBA64{R: 1, A: 65535})
	if _, e := ConvertContext(context.Background(), precise, Options{Mode: "hires-bitmap"}); e == nil {
		t.Error("higher source precision silently rounded")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := ConvertContext(ctx, s, Options{Mode: "hires-bitmap"}); !errors.Is(e, context.Canceled) {
		t.Error("cancellation ignored", e)
	}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	cs := &canceledSource{NRGBA: s, cancel: cancel}
	if _, e := ConvertContext(ctx, cs, Options{Mode: "hires-bitmap"}); !errors.Is(e, context.Canceled) || cs.reads > 256 {
		t.Error("cancellation not bounded inside pixel loop", cs.reads, e)
	}
	r, e := ConvertContext(context.Background(), s, Options{Mode: "hires-bitmap"})
	if e != nil {
		t.Fatal(e)
	}
	if e = EncodeContext(context.Background(), shortWriter{}, r, "c64.art-studio"); !errors.Is(e, io.ErrShortWrite) {
		t.Error("short write lost", e)
	}
	sentinel := errors.New("write sentinel")
	if e = EncodeContext(context.Background(), shortWriter{sentinel}, r, "c64.art-studio"); !errors.Is(e, sentinel) {
		t.Error("writer error lost", e)
	}
	for _, change := range []func(*Raster){func(v *Raster) { v.Width = 0 }, func(v *Raster) { v.Mode = "invalid" }, func(v *Raster) { v.Palette = nil }, func(v *Raster) { v.Indices = []byte{0} }, func(v *Raster) { v.Background = 16 }} {
		v := r
		change(&v)
		var out bytes.Buffer
		if e = EncodeContext(context.Background(), &out, v, "c64.art-studio"); e == nil || out.Len() != 0 {
			t.Error("invalid raster wrote output", e)
		}
	}
	// Current indices take precedence over retained private conversion packing.
	r.Indices[0] = 1
	var out bytes.Buffer
	if e = EncodeContext(context.Background(), &out, r, "c64.art-studio"); e != nil {
		t.Fatal(e)
	}
	side, e := ComponentsContext(context.Background(), r)
	if e != nil {
		t.Fatal(e)
	}
	d := decode(t, out.Bytes(), r, "c64.art-studio", side)
	if !bytes.Equal(d.Indices, r.Indices) {
		t.Error("stale conversion packing ignored current codes")
	}
	r.Indices[0] = 16
	out.Reset()
	if e = EncodeContext(context.Background(), &out, r, "c64.art-studio"); e == nil || out.Len() != 0 {
		t.Error("invalid current code escaped stale packing guard")
	}
}
func mathMaxInt() int { return int(^uint(0) >> 1) }
