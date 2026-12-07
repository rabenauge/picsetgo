package atarist

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image/color"
	"reflect"
	"testing"
)

type referenceCase struct {
	Name  string
	Input struct {
		Data    []byte
		Options Options
	}
	Expected struct {
		Accepted         bool
		FormatID, ModeID string
		Width, Height    int
		Aspect           struct{ Numerator, Denominator int }
		Profile          Profile
		Palette          []struct {
			R, G, B byte
			A       *byte
		}
		IndicesSHA256, RGBASHA256 string
		Components                map[string][]byte
		Metadata                  json.RawMessage
		Warnings                  json.RawMessage
		Preserved                 []Section
	}
}

func cases(t *testing.T) []referenceCase {
	t.Helper()
	var x struct{ Cases []referenceCase }
	loadReference(t, "decode-cases.json", &x)
	if len(x.Cases) != 120 {
		t.Fatal("actual reference scope changed", len(x.Cases))
	}
	return x.Cases
}
func digest(x []byte) string { v := sha256.Sum256(x); return hex.EncodeToString(v[:]) }
func sameJSON(t *testing.T, got any, want json.RawMessage, label string) {
	t.Helper()
	wire, e := json.Marshal(got)
	if e != nil {
		t.Fatal(e)
	}
	var a, b any
	if e = json.Unmarshal(wire, &a); e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(want, &b); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("%s differs\ngot%s\nwant%s", label, wire, want)
	}
}
func TestAtariSTActualOriginalFilesAndProfiles(t *testing.T) {
	for _, c := range cases(t) {
		t.Run(c.Name, func(t *testing.T) {
			before := bytes.Clone(c.Input.Data)
			h, inspectErr := InspectContext(context.Background(), c.Input.Data, c.Input.Options)
			got, e := DecodeContext(context.Background(), c.Input.Data, c.Input.Options)
			if !c.Expected.Accepted {
				if inspectErr == nil || e == nil || got != nil {
					t.Fatal("actual Original rejected input admitted", inspectErr, e)
				}
				return
			}
			if inspectErr != nil || e != nil || got == nil {
				t.Fatal("actual Original accepted input rejected", inspectErr, e)
			}
			if h.Width != c.Expected.Width || h.Height != c.Expected.Height || h.FormatID != c.Expected.FormatID || h.ModeID != c.Expected.ModeID || h.AspectX != c.Expected.Aspect.Numerator || h.AspectY != c.Expected.Aspect.Denominator {
				t.Fatal("inspected geometry/profile", h)
			}
			if got.Header != h {
				t.Fatal("preflight and decoder disagree")
			}
			if got.Pixels.Bounds().Dx() != h.Width || got.Pixels.Bounds().Dy() != h.Height || digest(got.Pixels.Pix) != c.Expected.RGBASHA256 || digest(got.Indices) != c.Expected.IndicesSHA256 {
				t.Fatal("native indices or any preview pixel differs")
			}
			if !reflect.DeepEqual(got.Profile, c.Expected.Profile) {
				t.Fatal("actual display profile differs", got.Profile, c.Expected.Profile)
			}
			if len(got.Palette) != len(c.Expected.Palette) {
				t.Fatal("palette count/order differs")
			}
			for i, col := range c.Expected.Palette {
				alpha := byte(255)
				if col.A != nil {
					alpha = *col.A
				}
				if got.Palette[i] != (color.NRGBA{R: col.R, G: col.G, B: col.B, A: alpha}) {
					t.Fatal("palette entry", i, got.Palette[i], col)
				}
			}
			if !reflect.DeepEqual(got.Components, c.Expected.Components) || !reflect.DeepEqual(got.Preserved, c.Expected.Preserved) {
				t.Fatal("native component/trailer bytes or presence differ")
			}
			sameJSON(t, got.Metadata, c.Expected.Metadata, "metadata")
			sameJSON(t, got.Warnings, c.Expected.Warnings, "warnings")
			if !bytes.Equal(c.Input.Data, before) {
				t.Fatal("decoder mutated borrowed source")
			}
		})
	}
}

type cancelPoll struct {
	context.Context
	left int
}

func (c *cancelPoll) Err() error {
	c.left--
	if c.left <= 0 {
		return context.Canceled
	}
	return nil
}
func TestAtariSTCancellationOwnershipAndInvalidOptions(t *testing.T) {
	fixture := cases(t)
	valid := fixture[0]
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if d, e := DecodeContext(ctx, valid.Input.Data, valid.Input.Options); d != nil || !errors.Is(e, context.Canceled) {
		t.Fatal("canceled start admitted", e)
	}
	if d, e := DecodeContext(nil, valid.Input.Data, valid.Input.Options); d != nil || e == nil {
		t.Fatal("nil context admitted")
	}
	if d, e := DecodeContext(&cancelPoll{Context: context.Background(), left: 8}, valid.Input.Data, valid.Input.Options); d != nil || !errors.Is(e, context.Canceled) {
		t.Fatal("row cancellation lost", e)
	}
	for _, c := range fixture {
		if c.Name != "pc-many-noops" {
			continue
		}
		input := append(bytes.Clone(c.Input.Data[:34]), bytes.Repeat([]byte{128}, 1<<20)...)
		input = append(input, c.Input.Data[34:]...)
		if _, e := InspectContext(&cancelPoll{Context: context.Background(), left: 3}, input, c.Input.Options); !errors.Is(e, context.Canceled) {
			t.Fatal("long no-op preflight ignored cancellation", e)
		}
	}
	d, e := DecodeContext(context.Background(), valid.Input.Data, valid.Input.Options)
	if e != nil {
		t.Fatal(e)
	}
	screen := bytes.Clone(d.Components["screen"])
	copy(valid.Input.Data, bytes.Repeat([]byte{0xff}, len(valid.Input.Data)))
	if !bytes.Equal(d.Components["screen"], screen) {
		t.Fatal("returned component aliases input")
	}
	for _, o := range []Options{{FormatID: "unknown"}, {FormatID: "atari-st.raw-planar", ModeID: "bad"}, {FormatID: "atari-st.raw-planar", ModeID: "st-low", Palette: make([]color.NRGBA, 257)}, {FormatID: "atari-st.raw-planar", ModeID: "st-high", Filename: string(bytes.Repeat([]byte{'a'}, 4097))}, {FormatID: "atari-st.raw-planar", ModeID: "st-high", Filename: "\xff"}} {
		if _, e := Inspect(make([]byte, 32000), o); e == nil {
			t.Fatal("invalid options admitted", o)
		}
	}
}
