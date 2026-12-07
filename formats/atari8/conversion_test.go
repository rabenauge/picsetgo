package atari8

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"io"
	"reflect"
	"strings"
	"testing"
	"unsafe"
)

type referenceImage struct {
	Width, Height int
	RGBA          []byte
}

func (i referenceImage) image() *image.NRGBA {
	return &image.NRGBA{Pix: i.RGBA, Stride: i.Width * 4, Rect: image.Rect(0, 0, i.Width, i.Height)}
}

type referenceEncode struct {
	Name     string
	Input    struct{ DecodeCase, Mutation string }
	Expected struct {
		Accepted bool
		Data     []byte
		FormatID string
		Warnings []Warning
	}
	RegistryExpected struct{ Accepted bool }
}
type referenceAnalysis struct {
	Name     string
	Input    referenceImage
	Target   Target
	Expected json.RawMessage
}
type referenceConversion struct {
	Name     string
	Input    referenceImage
	Target   Target
	Options  ConvertOptions
	Expected struct {
		Accepted bool
		Document referenceDocument
		Encoded  []byte
		Report   struct {
			Target   Target
			Steps    []Step
			Warnings []Warning
		}
	}
}
type fullReference struct {
	Decode  []referenceDecode
	Encode  []referenceEncode
	Analyze []referenceAnalysis
	Convert []referenceConversion
}

func completeReferences(t *testing.T) fullReference {
	t.Helper()
	var r fullReference
	loadReference(t, "cases.json", &r)
	if len(r.Encode) != 51 || len(r.Analyze) != 48 || len(r.Convert) != 81 {
		t.Fatal("incomplete encoding/conversion authority")
	}
	return r
}
func jsonValue(t *testing.T, v any) any {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	var r any
	if e = json.Unmarshal(b, &r); e != nil {
		t.Fatal(e)
	}
	return r
}
func TestEncodeActualAtari8(t *testing.T) {
	r := completeReferences(t)
	inputs := map[string]referenceDecode{}
	for _, c := range r.Decode {
		inputs[c.Name] = c
	}
	refusals := 0
	for _, c := range r.Encode {
		t.Run(c.Name, func(t *testing.T) {
			in, ok := inputs[c.Input.DecodeCase]
			if !ok {
				t.Fatal("encoder source missing")
			}
			d, e := DecodeContext(context.Background(), in.Input.Data, in.Input.Options)
			if e != nil {
				t.Fatal(e)
			}
			switch c.Input.Mutation {
			case "stale-preview-components":
				for i := range d.Pixels.Pix {
					d.Pixels.Pix[i] = 37
				}
				for i := range d.Native.Bitmap {
					d.Native.Bitmap[i] = 255
				}
				for i := range d.Native.Stored {
					d.Native.Stored[i] = 7
				}
			case "changed-indices":
				for i, v := range d.Indices {
					if v == 0 {
						d.Indices[i] = 14
					} else {
						d.Indices[i] = 0
					}
				}
			case "none":
			default:
				t.Fatal("unknown native mutation")
			}
			var out bytes.Buffer
			n, e := EncodeContext(context.Background(), &out, d, EncodeOptions{})
			if !c.Expected.Accepted {
				if e == nil {
					t.Fatal("rejected native document packed")
				}
				return
			}
			if e != nil || n != int64(len(c.Expected.Data)) || !bytes.Equal(out.Bytes(), c.Expected.Data) {
				t.Fatal("actual native encoder bytes differ", n, e)
			}
			if !c.RegistryExpected.Accepted {
				refusals++
				a, e := AnalyzeContext(context.Background(), d.Pixels, Target{FormatID: d.FormatID, ModeID: d.ModeID, Profile: &d.Profile})
				if e != nil || a.Valid {
					t.Fatal("native packing confused with registry Strict approval", e)
				}
			}
		})
	}
	if refusals != 8 {
		t.Fatal("registry/plugin boundary cases missing", refusals)
	}
}
func TestAnalyzeActualAtari8(t *testing.T) {
	for _, c := range completeReferences(t).Analyze {
		t.Run(c.Name, func(t *testing.T) {
			a, e := AnalyzeContext(context.Background(), c.Input.image(), c.Target)
			if e != nil {
				t.Fatal(e)
			}
			if !reflect.DeepEqual(jsonValue(t, a), jsonValue(t, c.Expected)) {
				t.Fatal("actual analysis issues/target/order differ", a, string(c.Expected))
			}
		})
	}
}
func TestConvertActualAtari8(t *testing.T) {
	for _, c := range completeReferences(t).Convert {
		t.Run(c.Name, func(t *testing.T) {
			v, e := ConvertContext(context.Background(), c.Input.image(), c.Target, c.Options)
			if !c.Expected.Accepted {
				if e == nil || v.Document != nil {
					t.Fatal("unsupported text/implicit geometry converted")
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			assertDocument(t, v.Document, c.Expected.Document)
			if !reflect.DeepEqual(v.Steps, c.Expected.Report.Steps) {
				t.Fatal("actual conversion report differs", v.Steps, c.Expected.Report.Steps)
			}
			var out bytes.Buffer
			n, e := EncodeContext(context.Background(), &out, v.Document, EncodeOptions{})
			if e != nil || n != int64(len(c.Expected.Encoded)) || !bytes.Equal(out.Bytes(), c.Expected.Encoded) {
				t.Fatal("converted native output differs", n, e)
			}
			budget, e := ConversionBytes(c.Input.Width, c.Input.Height, c.Target)
			if e != nil || budget < v.Document.PayloadBytes {
				t.Fatal("conversion reservation omits result", budget, e)
			}
		})
	}
}

type badWriter struct {
	count int
	err   error
}

func (w *badWriter) Write(p []byte) (int, error) { return w.count, w.err }

type cancelWriter struct {
	cancel context.CancelFunc
	count  int
}

func (w *cancelWriter) Write(p []byte) (int, error) {
	w.count += len(p)
	w.cancel()
	return len(p), nil
}

type brokenImage struct{ value color.Color }

func (brokenImage) Bounds() image.Rectangle   { return image.Rect(0, 0, 1, 1) }
func (brokenImage) ColorModel() color.Model   { return color.NRGBAModel }
func (i brokenImage) At(int, int) color.Color { return i.value }
func TestAtari8NativeOwnershipGeometryAndWriters(t *testing.T) {
	r := completeReferences(t)
	var c referenceConversion
	for _, v := range r.Convert {
		if v.Name == "atari8.raw/antic-f/pal" {
			c = v
			break
		}
	}
	if c.Name == "" {
		t.Fatal("native source missing")
	}
	// The same actual input with a nonzero rectangle origin must produce the
	// exact captured native result, without relying on Image.At starting at zero.
	img := image.NewNRGBA(image.Rect(7, -3, 7+c.Input.Width, -3+c.Input.Height))
	copy(img.Pix, c.Input.RGBA)
	v, e := ConvertContext(context.Background(), img, c.Target, c.Options)
	if e != nil {
		t.Fatal(e)
	}
	assertDocument(t, v.Document, c.Expected.Document)
	small, e := ConversionBytes(c.Input.Width, c.Input.Height, c.Target)
	if e != nil {
		t.Fatal(e)
	}
	large, e := ConversionBytes(16384, 1024, c.Target)
	if e != nil || large != small || large > 4<<20 {
		t.Fatal("source-sized conversion allocation", small, large, e)
	}
	if AnalysisBytes() < 2<<20 || AnalysisBytes() > 4<<20 {
		t.Fatal("visible color analysis has no bounded storage estimate")
	}
	for _, size := range [][2]int{{0, 1}, {16385, 1}, {16384, 16384}} {
		if _, e := ConversionBytes(size[0], size[1], c.Target); e == nil {
			t.Fatal("bad source geometry admitted", size)
		}
	}
	var nilImage *image.NRGBA
	for _, source := range []image.Image{nil, nilImage, brokenImage{}, brokenImage{color.NRGBA64{R: 1, A: 65535}}} {
		if a, e := AnalyzeContext(context.Background(), source, c.Target); e == nil || a.Valid {
			t.Fatal("broken analysis input accepted")
		}
		if v, e := ConvertContext(context.Background(), source, c.Target, ConvertOptions{Resize: "nearest"}); e == nil || v.Document != nil {
			t.Fatal("broken conversion source accepted")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := AnalyzeContext(ctx, img, c.Target); !errors.Is(e, context.Canceled) {
		t.Fatal("analysis ignored cancellation", e)
	}
	if _, e := ConvertContext(ctx, img, c.Target, c.Options); !errors.Is(e, context.Canceled) {
		t.Fatal("conversion ignored cancellation", e)
	}
	for _, opts := range []ConvertOptions{{Resize: "guess"}, {Dither: "invented"}} {
		if _, e := ConvertContext(context.Background(), img, c.Target, opts); e == nil {
			t.Fatal("unsupported conversion option accepted")
		}
	}
	if _, e := ConvertContext(nil, img, c.Target, c.Options); e == nil {
		t.Fatal("nil context accepted")
	}
	bad := c.Target
	bad.ModeID = strings.Repeat("x", 65)
	if _, e := AnalyzeContext(context.Background(), img, bad); e == nil {
		t.Fatal("excessive target admitted")
	}
	flag := true
	backing := strings.Repeat("x", 8<<20) + "hint"
	target := c.Target
	target.Profile = &Profile{Hardware: backing[len(backing)-4:], VideoStandard: "pal", Interlaced: &flag}
	a, e := AnalyzeContext(context.Background(), img, target)
	if e != nil {
		t.Fatal(e)
	}
	v, e = ConvertContext(context.Background(), img, target, c.Options)
	if e != nil {
		t.Fatal(e)
	}
	if unsafe.StringData(a.Target.Profile.Hardware) == unsafe.StringData(target.Profile.Hardware) || unsafe.StringData(v.Document.Profile.Hardware) == unsafe.StringData(target.Profile.Hardware) {
		t.Fatal("returned metadata pins caller backing")
	}
	flag = false
	if !*a.Target.Profile.Interlaced || !*v.Document.Profile.Interlaced {
		t.Fatal("returned profile borrows caller flag")
	}
	img.Pix[0] ^= 255
	assertDocument(t, v.Document, func() referenceDocument {
		d := c.Expected.Document
		d.DisplayProfile = Profile{Hardware: "hint", VideoStandard: "pal", Interlaced: func() *bool { v := true; return &v }()}
		return d
	}())
	d := v.Document
	var nilWriter *badWriter
	for _, w := range []io.Writer{nil, nilWriter} {
		if n, e := EncodeContext(context.Background(), w, d, EncodeOptions{}); e == nil || n != 0 {
			t.Fatal("nil writer admitted")
		}
	}
	if n, e := EncodeContext(ctx, io.Discard, d, EncodeOptions{}); !errors.Is(e, context.Canceled) || n != 0 {
		t.Fatal("canceled native write", n, e)
	}
	for _, w := range []*badWriter{{count: 0}, {count: -1}, {count: MaxInputBytes}, {err: io.ErrClosedPipe}} {
		if n, e := EncodeContext(context.Background(), w, d, EncodeOptions{}); e == nil || n < 0 || n > 7680 {
			t.Fatal("invalid/short/error write admitted", n, e)
		}
	}
	wctx, wcancel := context.WithCancel(context.Background())
	w := &cancelWriter{cancel: wcancel}
	if n, e := EncodeContext(wctx, w, d, EncodeOptions{}); !errors.Is(e, context.Canceled) || n != int64(w.count) {
		t.Fatal("admitted canceled writer misreported", n, e)
	}
	if n, e := EncodeContext(context.Background(), io.Discard, nil, EncodeOptions{}); e == nil || n != 0 {
		t.Fatal("nil native document admitted")
	}
	empty := &Decoded{Header: Header{FormatID: "atari8.raw", ModeID: "antic-2-text", Kind: "charset"}}
	if n, e := EncodeContext(context.Background(), io.Discard, empty, EncodeOptions{}); e != nil || n != 0 {
		t.Fatal("actual empty charset screen packing changed", n, e)
	}
	if n, e := EncodeContext(context.Background(), nilWriter, empty, EncodeOptions{}); e == nil || n != 0 {
		t.Fatal("empty native payload bypassed writer validation")
	}
	invalid := *d
	invalid.Width--
	if _, e := EncodeContext(context.Background(), io.Discard, &invalid, EncodeOptions{}); e == nil {
		t.Fatal("noncanonical native geometry admitted")
	}
}
