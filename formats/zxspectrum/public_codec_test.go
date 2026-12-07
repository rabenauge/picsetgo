package zxspectrum_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"io"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/rabenauge/picsetgo/formats/zxspectrum"
)

type rgb struct{ R, G, B byte }
type decodedReference struct {
	FormatID, ModeID                                          string
	Width, Height                                             int
	Profile                                                   zxspectrum.Profile
	Palette                                                   []rgb
	IndicesSHA256, RgbaSHA256, BitmapSHA256, AttributesSHA256 string
	Metadata                                                  struct{ FlashCells int }
	Warnings                                                  []zxspectrum.Warning
}
type outcome[T any] struct {
	Accepted bool
	Value    T
	Error    struct{ Code, Message string }
}
type imageReference struct {
	Width, Height int
	RGBA          []byte
}
type codecReference struct {
	Sources map[string]string
	Drift   []string
	Images  map[string]imageReference
	Decode  []struct {
		Name     string
		Data     []byte
		Options  zxspectrum.Options
		Expected outcome[decodedReference]
	}
	Encode []struct {
		Name, Image, FormatID string
		Bitmap, Attributes    []byte
		Expected              outcome[struct {
			Data    []byte
			Decoded decodedReference
		}]
	}
	Probe []struct {
		Size     int
		Filename string
		Expected *zxspectrum.ProbeResult
	}
	Analyze []struct {
		Name, Image string
		Target      json.RawMessage
		Expected    outcome[json.RawMessage]
	}
	Convert []struct {
		Name, Image     string
		Target, Options json.RawMessage
		Expected        outcome[struct {
			Decoded decodedReference
			Steps   json.RawMessage
			Data    []byte
		}]
	}
}

func references(t *testing.T) codecReference {
	t.Helper()
	var r codecReference
	loadReference(t, "ts-spectrum.json", &r)
	if len(r.Drift) != 0 || len(r.Sources) < 2 {
		t.Fatal("authority drift or missing sources")
	}
	return r
}
func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func jsonEqual(t *testing.T, actual, expected any) {
	t.Helper()
	a, e := json.Marshal(actual)
	if e != nil {
		t.Fatal(e)
	}
	b, e := json.Marshal(expected)
	if e != nil {
		t.Fatal(e)
	}
	var av, bv any
	if e = json.Unmarshal(a, &av); e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(b, &bv); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(av, bv) {
		t.Fatalf("JSON actual %s\nexpected %s", a, b)
	}
}
func checkDecoded(t *testing.T, d *zxspectrum.Decoded, w decodedReference) {
	t.Helper()
	if d == nil {
		t.Fatal("nil decoded result")
	}
	if d.FormatID != w.FormatID || d.ModeID != w.ModeID || d.Width != w.Width || d.Height != w.Height {
		t.Fatal("decoded geometry/identity mismatch")
	}
	for name, v := range map[string][2]string{"indices": {digest(d.Indices), w.IndicesSHA256}, "RGBA": {digest(d.Pixels.Pix), w.RgbaSHA256}, "bitmap": {digest(d.Bitmap), w.BitmapSHA256}, "attributes": {digest(d.Attributes), w.AttributesSHA256}} {
		if v[0] != v[1] {
			t.Fatalf("%s digest actual %s expected %s", name, v[0], v[1])
		}
	}
	if d.FlashCells != w.Metadata.FlashCells {
		t.Fatal("FLASH count")
	}
	jsonEqual(t, d.Profile, w.Profile)
	jsonEqual(t, d.Warnings, w.Warnings)
	if len(d.Palette) != len(w.Palette) {
		t.Fatal("palette length")
	}
	for i, c := range d.Palette {
		q := w.Palette[i]
		if c != (color.NRGBA{R: q.R, G: q.G, B: q.B, A: 255}) {
			t.Fatalf("palette[%d] %v expected %v", i, c, q)
		}
	}
}
func sourceImage(r imageReference) *image.NRGBA {
	return &image.NRGBA{Pix: append([]byte(nil), r.RGBA...), Stride: r.Width * 4, Rect: image.Rect(0, 0, r.Width, r.Height)}
}

// Wrong bitmap interleave, palette intensity, FLASH phase or missing profile
// warnings breaks independently executed Original/reference output here.
func TestSpectrumPublicDecodeOriginalReferences(t *testing.T) {
	r := references(t)
	for _, c := range r.Decode {
		t.Run(c.Name, func(t *testing.T) {
			h, e := zxspectrum.InspectContext(context.Background(), c.Data, c.Options)
			if !c.Expected.Accepted {
				if e == nil || !strings.Contains(e.Error(), c.Expected.Error.Message) {
					t.Fatalf("inspect error %v", e)
				}
				if _, e = zxspectrum.DecodeContext(context.Background(), c.Data, c.Options); e == nil {
					t.Fatal("invalid decode accepted")
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			d, e := zxspectrum.DecodeContext(context.Background(), c.Data, c.Options)
			if e != nil {
				t.Fatal(e)
			}
			checkDecoded(t, d, c.Expected.Value)
			payload := len(d.Pixels.Pix) + len(d.Indices) + len(d.Bitmap) + len(d.Attributes) + len(d.Palette)*4
			if h.PayloadBytes < int64(payload) {
				t.Fatalf("allowance %d < payload %d", h.PayloadBytes, payload)
			}
		})
	}
}
func TestSpectrumPublicProbeOriginalReferences(t *testing.T) {
	r := references(t)
	for _, c := range r.Probe {
		jsonEqual(t, zxspectrum.Probe(make([]byte, c.Size), c.Filename), c.Expected)
	}
}

// Regeneration from source RGB, cell ties and stale/partial native component
// selection are compared to actual plugin bytes, not a second Go encoder.
func TestSpectrumPublicEncodeOriginalReferences(t *testing.T) {
	r := references(t)
	for _, c := range r.Encode {
		t.Run(c.Name, func(t *testing.T) {
			var out bytes.Buffer
			n, e := zxspectrum.EncodeContext(context.Background(), &out, sourceImage(r.Images[c.Image]), zxspectrum.EncodeOptions{FormatID: c.FormatID, Bitmap: c.Bitmap, Attributes: c.Attributes})
			if !c.Expected.Accepted {
				if e == nil || !strings.Contains(e.Error(), c.Expected.Error.Message) || n != 0 || out.Len() != 0 {
					t.Fatalf("invalid encode: n%d error%v bytes%d", n, e, out.Len())
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			if n != 6912 || !bytes.Equal(out.Bytes(), c.Expected.Value.Data) {
				t.Fatalf("encoded mismatch: n%d hash%s expected%s", n, digest(out.Bytes()), digest(c.Expected.Value.Data))
			}
			d, e := zxspectrum.DecodeContext(context.Background(), out.Bytes(), zxspectrum.Options{})
			if e != nil {
				t.Fatal(e)
			}
			checkDecoded(t, d, c.Expected.Value.Decoded)
		})
	}
}
func TestSpectrumPublicOwnedDecodeAndLegacyIndependence(t *testing.T) {
	input := make([]byte, 6912)
	input[0] = 128
	input[6144] = 0x81
	flag := false
	o := zxspectrum.Options{Profile: &zxspectrum.Profile{Hardware: "custom", Interlaced: &flag}}
	d, e := zxspectrum.DecodeContext(context.Background(), input, o)
	if e != nil {
		t.Fatal(e)
	}
	input[0] = 0
	input[6144] = 0
	flag = true
	o.Profile.Hardware = "mutated"
	if d.Bitmap[0] != 128 || d.Attributes[0] != 0x81 || d.Indices[0] != 1 || d.Pixels.NRGBAAt(0, 0).B != 205 || d.Profile.Hardware != "custom" || *d.Profile.Interlaced {
		t.Fatal("borrowed result or wrong normal color")
	}
	d.Bitmap[0] = 0
	d.Indices[0] = 7
	d.Palette[1].B = 1
	if d.Pixels.NRGBAAt(0, 0).B != 205 {
		t.Fatal("decoded result arrays alias")
	}
	pal := zxspectrum.CanonicalPalette()
	pal[1].B = 1
	if zxspectrum.CanonicalPalette()[1].B != 205 {
		t.Fatal("global palette leaked")
	}
	input[0] = 128
	input[6144] = 0x81
	legacy, e := (zxspectrum.Decoder{}).Decode(input)
	if e != nil {
		t.Fatal(e)
	}
	if color.NRGBAModel.Convert(legacy.Image.At(0, 0)).(color.NRGBA).B != 215 || len(legacy.Frames) != 2 || legacy.Frames[0].Delay != 32 {
		t.Fatal("legacy changed")
	}
}

type brokenWriter struct {
	n   int
	err error
}

func (w brokenWriter) Write(p []byte) (int, error) { return min(w.n, len(p)), w.err }

type cancellingImage struct {
	image.Image
	cancel context.CancelFunc
	calls  int
}

func (i *cancellingImage) At(x, y int) color.Color {
	i.calls++
	if i.calls == 100 {
		i.cancel()
	}
	return i.Image.At(x, y)
}
func TestSpectrumPublicEncodeCancellationWritersAndInvalidInputs(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 256, 192))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := zxspectrum.DecodeContext(ctx, make([]byte, 6912), zxspectrum.Options{}); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	if _, e := zxspectrum.EncodeContext(ctx, io.Discard, img, zxspectrum.EncodeOptions{FormatID: "zx-spectrum.scr", Bitmap: make([]byte, 6144), Attributes: make([]byte, 768)}); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	ci := &cancellingImage{Image: img, cancel: cancel}
	var out bytes.Buffer
	if n, e := zxspectrum.EncodeContext(ctx, &out, ci, zxspectrum.EncodeOptions{}); !errors.Is(e, context.Canceled) || n != 0 || out.Len() != 0 {
		t.Fatalf("cancel output %d,%v", n, e)
	}
	failure := errors.New("disk full")
	for _, c := range []struct {
		w     io.Writer
		want  error
		count int64
	}{{brokenWriter{17, nil}, io.ErrShortWrite, 17}, {brokenWriter{23, failure}, failure, 23}} {
		n, e := zxspectrum.EncodeContext(context.Background(), c.w, img, zxspectrum.EncodeOptions{})
		if !errors.Is(e, c.want) || n != c.count {
			t.Fatalf("write count%d error%v", n, e)
		}
	}
	var nilImage *image.NRGBA
	var nilWriter *bytes.Buffer
	for _, c := range []struct {
		ctx context.Context
		w   io.Writer
		im  image.Image
	}{{nil, io.Discard, img}, {context.Background(), nil, img}, {context.Background(), nilWriter, img}, {context.Background(), io.Discard, nilImage}, {context.Background(), io.Discard, nil}} {
		if _, e := zxspectrum.EncodeContext(c.ctx, c.w, c.im, zxspectrum.EncodeOptions{}); e == nil {
			t.Fatal("invalid context/writer/image accepted")
		}
	}
	if _, e := zxspectrum.DecodeContext(nil, make([]byte, 6912), zxspectrum.Options{}); e == nil {
		t.Fatal("nil context accepted")
	}
	if _, e := zxspectrum.InspectContext(context.Background(), make([]byte, 6912), zxspectrum.Options{Profile: &zxspectrum.Profile{Hardware: strings.Repeat("x", 129)}}); e == nil {
		t.Fatal("unbounded profile accepted")
	}
	// Nonzero-origin input must produce the same visible screen bytes.
	r := references(t)
	original := sourceImage(r.Images["rank-ties"])
	shifted := &image.NRGBA{Pix: original.Pix, Stride: original.Stride, Rect: original.Rect.Add(image.Pt(37, -12))}
	var a, b bytes.Buffer
	if _, e := zxspectrum.EncodeContext(context.Background(), &a, original, zxspectrum.EncodeOptions{}); e != nil {
		t.Fatal(e)
	}
	if _, e := zxspectrum.EncodeContext(context.Background(), &b, shifted, zxspectrum.EncodeOptions{}); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Fatal("origin changed encoding")
	}
}

// A result that keeps a short substring's original backing block defeats the
// decoder's fixed reservation allowance even when the caller drops its options.
func TestSpectrumPublicProfileDetachesSubstringBacking(t *testing.T) {
	backing := strings.Repeat("profile-data-", 1024)
	p := &zxspectrum.Profile{Hardware: backing[100:107], VideoStandard: backing[200:207], PaletteID: backing[300:307]}
	d, e := zxspectrum.DecodeContext(context.Background(), make([]byte, 6912), zxspectrum.Options{Profile: p})
	if e != nil {
		t.Fatal(e)
	}
	c, e := zxspectrum.ConvertContext(context.Background(), image.NewNRGBA(image.Rect(0, 0, 256, 192)), zxspectrum.Target{Profile: p}, zxspectrum.ConvertOptions{})
	if e != nil {
		t.Fatal(e)
	}
	for name, result := range map[string]zxspectrum.Profile{"decode": d.Profile, "convert": c.Document.Profile} {
		for _, field := range [][2]string{{result.Hardware, p.Hardware}, {result.VideoStandard, p.VideoStandard}, {result.PaletteID, p.PaletteID}} {
			if field[0] != field[1] {
				t.Errorf("%s changed profile value", name)
			}
			if unsafe.StringData(field[0]) == unsafe.StringData(field[1]) {
				t.Errorf("%s retained caller substring backing", name)
			}
		}
	}
	runtime.KeepAlive(backing)
}
