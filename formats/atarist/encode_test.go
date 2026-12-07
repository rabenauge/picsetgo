package atarist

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
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rabenauge/picsetgo/formats/degas"
)

type encodeReferenceCase struct {
	Name, FormatID         string
	IndicesFile            string
	RejectOutOfRange       bool
	RejectInvalidAnimation bool
	Raster                 Raster
	Options                EncodeOptions
	Expected               struct {
		Accepted     bool
		File, SHA256 string
		Warnings     []Warning
		Decoded      struct{ IndicesSHA256 string }
	}
}

func exportReference(t *testing.T) []encodeReferenceCase {
	t.Helper()
	var cases []encodeReferenceCase
	for _, manifest := range []struct {
		file  string
		count int
	}{
		{"export-cases.json", 31},
		{"compressed-export-cases.json", 26},
		{"remaining-export-cases.json", 32},
	} {
		data, err := os.ReadFile(filepath.Join("../../testimgs/atarist", manifest.file))
		if err != nil {
			t.Fatal(err)
		}
		var part []encodeReferenceCase
		if err := json.Unmarshal(data, &part); err != nil {
			t.Fatal(err)
		}
		if len(part) != manifest.count {
			t.Fatalf("%s: want %d handoff cases, got %d", manifest.file, manifest.count, len(part))
		}
		cases = append(cases, part...)
	}
	var err error
	for i := range cases {
		cases[i].Raster.Indices, err = os.ReadFile(filepath.Join("../../testimgs/atarist", cases[i].IndicesFile))
		if err != nil {
			t.Fatal(err)
		}
	}
	return cases
}

func canonicalExport(t *testing.T, v any) any {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	var x any
	if e = json.Unmarshal(b, &x); e != nil {
		t.Fatal(e)
	}
	return x
}
func exportHash(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func TestAtariSTEncodeActualOriginal(t *testing.T) {
	for _, c := range exportReference(t) {
		t.Run(c.Name, func(t *testing.T) {
			before := canonicalExport(t, c.Raster)
			var out bytes.Buffer
			warnings, e := EncodeContext(context.Background(), &out, c.Raster, c.FormatID, c.Options)
			if !reflect.DeepEqual(before, canonicalExport(t, c.Raster)) {
				t.Fatal("encoder mutated borrowed native input")
			}
			if !c.Expected.Accepted || c.RejectOutOfRange || c.RejectInvalidAnimation {
				if e == nil || out.Len() != 0 {
					t.Fatal("invalid native input emitted", out.Len(), e)
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			expected, e := os.ReadFile(filepath.Join("../../testimgs/atarist", c.Expected.File))
			if e != nil {
				t.Fatal(e)
			}
			if exportHash(expected) != c.Expected.SHA256 {
				t.Fatal("reference image checksum changed")
			}
			if !bytes.Equal(out.Bytes(), expected) {
				t.Fatalf("actual Original bytes differ: actual %d/%s expected %d/%s", out.Len(), exportHash(out.Bytes()), len(expected), exportHash(expected))
			}
			if !reflect.DeepEqual(canonicalExport(t, warnings), canonicalExport(t, c.Expected.Warnings)) {
				t.Fatal("actual omission warnings differ", warnings, c.Expected.Warnings)
			}
			var indices []byte
			if c.FormatID == "atari-st.degas" || c.FormatID == "atari-st.degas-compressed" {
				decoded, err := (degas.Decoder{}).Decode(out.Bytes())
				if err != nil {
					t.Fatal(err)
				}
				indices = decoded.Image.(*image.Paletted).Pix
			} else {
				decoded, err := DecodeContext(context.Background(), out.Bytes(), Options{FormatID: c.FormatID, ModeID: c.Raster.ModeID, Palette: c.Raster.Palette, Profile: &c.Raster.Profile})
				if err != nil {
					t.Fatal(err)
				}
				indices = decoded.Indices
			}
			if exportHash(indices) != c.Expected.Decoded.IndicesSHA256 {
				t.Fatal("decoded indices differ from the handoff reference")
			}
		})
	}
}

type exportPartialWriter struct{}

func (exportPartialWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }

type exportFailWriter struct{ err error }

func (w exportFailWriter) Write([]byte) (int, error) { return 0, w.err }

type exportCancelWriter struct{ cancel context.CancelFunc }

func (w exportCancelWriter) Write(p []byte) (int, error) { w.cancel(); return len(p), nil }

type exportPollContext struct {
	context.Context
	remaining int
}

func (c *exportPollContext) Err() error {
	c.remaining--
	if c.remaining <= 0 {
		return context.Canceled
	}
	return nil
}
func TestAtariSTEncodeWriterCancellationAndBounds(t *testing.T) {
	r := Raster{ModeID: "st-low", Width: 320, Height: 200, Indices: make([]byte, 64000), Palette: []color.NRGBA{{R: 255, A: 255}}, Profile: Profile{Hardware: "st", VideoStandard: "pal"}}
	if EncodingBytes() != 128<<10 {
		t.Fatal("encoding reservation contract changed")
	}
	mode, e := ResolveTarget(Target{FormatID: "atari-st.degas", ModeID: r.ModeID, Profile: r.Profile})
	if e != nil || mode.Width != 320 || mode.Height != 200 || mode.Planes != 4 || mode.MaxColors != 16 || mode.ComponentBits != 3 {
		t.Fatal("target mode contract", mode, e)
	}
	for _, target := range []Target{{FormatID: "unknown"}, {ModeID: "unknown"}, {FormatID: "atari-st.neochrome", ModeID: "st-medium"}, {Profile: Profile{Hardware: "aga"}}, {ModeID: "st-high", Profile: Profile{VideoStandard: "ntsc"}}} {
		if _, e := ResolveTarget(target); e == nil {
			t.Fatal("invalid target accepted", target)
		}
	}
	invalids := []Raster{{}, r, r, r, r, r}
	invalids[1].Width = 321
	invalids[2].Indices = r.Indices[:63999]
	invalids[3].Palette = make([]color.NRGBA, 257)
	invalids[4].Preserved = make([]Section, 257)
	invalids[5].ColorAnimation = []byte{}
	for _, bad := range invalids {
		var out bytes.Buffer
		if _, e := EncodeContext(context.Background(), &out, bad, "atari-st.degas", EncodeOptions{}); e == nil || out.Len() != 0 {
			t.Fatal("invalid writer input emitted", out.Len(), e)
		}
	}
	var out bytes.Buffer
	if _, e := EncodeContext(nil, &out, r, "atari-st.degas", EncodeOptions{}); e == nil {
		t.Fatal("nil context accepted")
	}
	var nilWriter *bytes.Buffer
	for _, w := range []io.Writer{nil, nilWriter} {
		if _, e := EncodeContext(context.Background(), w, r, "atari-st.degas", EncodeOptions{}); e == nil {
			t.Fatal("nil writer accepted")
		}
	}
	if _, e := EncodeContext(context.Background(), exportPartialWriter{}, r, "atari-st.degas", EncodeOptions{}); !errors.Is(e, io.ErrShortWrite) {
		t.Fatal("short write lost", e)
	}
	failure := errors.New("native output failure")
	if _, e := EncodeContext(context.Background(), exportFailWriter{failure}, r, "atari-st.degas", EncodeOptions{}); !errors.Is(e, failure) {
		t.Fatal("writer error lost", e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := EncodeContext(ctx, &out, r, "atari-st.degas", EncodeOptions{}); !errors.Is(e, context.Canceled) || out.Len() != 0 {
		t.Fatal("pre-canceled writer emitted", e)
	}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	if _, e := EncodeContext(ctx, exportCancelWriter{cancel}, r, "atari-st.degas", EncodeOptions{}); !errors.Is(e, context.Canceled) {
		t.Fatal("active writer ignored cancellation", e)
	}
	if _, e := EncodeContext(&exportPollContext{Context: context.Background(), remaining: 4}, io.Discard, r, "atari-st.degas", EncodeOptions{}); !errors.Is(e, context.Canceled) {
		t.Fatal("packing scan ignored cancellation", e)
	}
	half := make([]byte, 32<<20)
	r.Preserved = []Section{{ID: "degas.trailing", Data: half}, {ID: "degas.trailing", Data: half}, {ID: "degas.trailing", Data: []byte{1}}}
	if _, e := EncodeContext(context.Background(), &out, r, "atari-st.degas", EncodeOptions{PreserveUnknown: true}); e == nil || out.Len() != 0 {
		t.Fatal("oversized preserved output emitted", e)
	}
}

func TestAtariSTEncodeRejectsOverflowBeforeWriting(t *testing.T) {
	for _, tc := range []struct {
		mode          string
		width, height int
		invalid       byte
	}{
		{"st-low", 320, 200, 16},
		{"st-medium", 640, 200, 4},
		{"st-high", 640, 400, 2},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			r := Raster{ModeID: tc.mode, Width: tc.width, Height: tc.height, Indices: make([]byte, tc.width*tc.height)}
			// Even an invalid final pixel must be found before the header is written.
			r.Indices[len(r.Indices)-1] = tc.invalid
			var out bytes.Buffer
			if _, err := EncodeContext(context.Background(), &out, r, "atari-st.degas", EncodeOptions{}); err == nil || out.Len() != 0 {
				t.Fatalf("overflow was not rejected before output: error=%v, bytes=%d", err, out.Len())
			}
		})
	}
}

type failingSectionWriter struct {
	remaining int
	err       error
}

func (w *failingSectionWriter) Write(data []byte) (int, error) {
	if w.remaining == 0 {
		return 0, w.err
	}
	w.remaining--
	return len(data), nil
}

func TestAtariSTEncodePropagatesErrorsInEverySection(t *testing.T) {
	r := Raster{ModeID: "st-low", Width: 320, Height: 200, Indices: make([]byte, 64000), ColorAnimation: make([]byte, 32)}
	failure := errors.New("write failed")
	for _, accepted := range []int{0, 1, 2} {
		for _, err := range []error{nil, failure} {
			writer := &failingSectionWriter{remaining: accepted, err: err}
			_, got := EncodeContext(context.Background(), writer, r, "atari-st.degas", EncodeOptions{})
			want := err
			if want == nil {
				want = io.ErrShortWrite
			}
			if !errors.Is(got, want) {
				t.Fatalf("after %d sections: got %v, want %v", accepted, got, want)
			}
		}
	}
}
