package amigaplanar

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/color"
	"io"
	"testing"
)

type referenceProfile struct {
	Hardware, VideoStandard string
	Interlaced              bool
}
type referenceRaster struct {
	ModeID                string
	Profile               referenceProfile
	Width, Height, Planes int
	Indices, Mask         []byte
	Palette               []struct {
		R, G, B byte
		A       *byte
	}
	CAMG             uint32
	TransparentColor uint16
	Preserved        []struct {
		ID   string
		Data []byte
	}
}

func (r referenceRaster) native() (Raster, Profile) {
	palette := make([]color.NRGBA, len(r.Palette))
	for i, c := range r.Palette {
		a := byte(255)
		if c.A != nil {
			a = *c.A
		}
		palette[i] = color.NRGBA{R: c.R, G: c.G, B: c.B, A: a}
	}
	chunks := make([]Chunk, len(r.Preserved))
	for i, c := range r.Preserved {
		chunks[i] = Chunk{ID: c.ID, Data: c.Data}
	}
	return Raster{Width: r.Width, Height: r.Height, Planes: r.Planes, Indices: r.Indices, Mask: r.Mask, Palette: palette, CAMG: r.CAMG, TransparentColor: r.TransparentColor, Preserved: chunks}, Profile{ModeID: r.ModeID, Hardware: r.Profile.Hardware, VideoStandard: r.Profile.VideoStandard, Interlaced: r.Profile.Interlaced}
}

type referenceCase struct {
	Name                             string
	Input                            referenceRaster
	Compression                      string
	ILBM, RowInterleaved, PlaneMajor []byte
}
type referenceError struct {
	Name      string
	Document  referenceRaster
	ErrorCode string
}
type referenceFixture struct {
	Cases    []referenceCase
	Errors   []referenceError
	ZipCases []json.RawMessage
	Fallback []json.RawMessage
	Modes    []struct {
		ID               string
		HardwareProfiles []string
		BitsPerPixel     int
		Palette          struct{ DisplayColorLimit, StorableColorEntries int }
		DisplayVariants  []struct {
			VideoStandard   string
			Interlaced      bool
			PixelAspect     struct{ Numerator, Denominator int }
			NominalPageSize struct{ Width, Height int }
		}
	}
}

func fixture(t *testing.T) referenceFixture {
	t.Helper()
	var out referenceFixture
	loadReference(t, "ts-amiga-exchange.json", &out)
	if len(out.Cases) != 341 || len(out.Errors) != 7 || len(out.ZipCases) != 38 || len(out.Fallback) != 28 || len(out.Modes) != 7 {
		t.Fatal("Actual Original reference scope incomplete")
	}
	return out
}
func TestProfileActualModes(t *testing.T) {
	f := fixture(t)
	for _, mode := range f.Modes {
		for _, hardware := range mode.HardwareProfiles {
			for _, v := range mode.DisplayVariants {
				p := Profile{ModeID: mode.ID, Hardware: hardware, VideoStandard: v.VideoStandard, Interlaced: v.Interlaced}
				m, e := ResolveProfile(p)
				if e != nil {
					t.Fatal(p, e)
				}
				if m.MaxPlanes != mode.BitsPerPixel || m.MaxColors != mode.Palette.DisplayColorLimit || m.StoredColors != mode.Palette.StorableColorEntries || m.AspectX != v.PixelAspect.Numerator || m.AspectY != v.PixelAspect.Denominator || m.PageWidth != v.NominalPageSize.Width || m.PageHeight != v.NominalPageSize.Height {
					t.Error("profile differs from actual Original", p, m)
				}
			}
		}
	}
	for _, p := range []Profile{{ModeID: "ocs-ham6"}, {ModeID: "aga-ham8"}, {ModeID: "unknown"}, {ModeID: "ecs-superhires-indexed", Hardware: "ocs"}, {ModeID: "aga-indexed", Hardware: "ecs"}, {ModeID: "ocs-indexed", VideoStandard: "secam"}, {ModeID: "ocs-indexed", Hardware: "unknown"}} {
		if _, e := ResolveProfile(p); e == nil {
			t.Error("unsupported profile accepted", p)
		}
	}
}
func TestPlanarActualReferenceRowsAndLimits(t *testing.T) {
	f := fixture(t)
	for _, c := range f.Cases {
		t.Run(c.Name, func(t *testing.T) {
			r, p := c.Input.native()
			before := append([]byte(nil), r.Indices...)
			if _, e := Validate(r, p); e != nil {
				t.Fatal("actual encoder accepted this raster", e)
			}
			for _, entry := range []struct {
				layout string
				want   []byte
			}{{"row-interleaved", c.RowInterleaved}, {"plane-major", c.PlaneMajor}} {
				var out bytes.Buffer
				if e := WritePlanar(context.Background(), &out, r, p, entry.layout); e != nil || !bytes.Equal(out.Bytes(), entry.want) {
					t.Fatal("actual planar bytes differ", entry.layout, e)
				}
				var visited bytes.Buffer
				if e := WalkRows(context.Background(), r, p, entry.layout, func(row []byte) error { _, e := visited.Write(row); return e }); e != nil || !bytes.Equal(visited.Bytes(), entry.want) {
					t.Fatal("row visitor changed layout", entry.layout, e)
				}
			}
			if !bytes.Equal(before, r.Indices) {
				t.Error("encoder changed borrowed indices")
			}
		})
	}
	for _, c := range f.Errors {
		if c.Name == "bad/partial-alpha" {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			r, p := c.Document.native()
			if _, e := Validate(r, p); e == nil {
				t.Error("accepted actual reference validation failure", c.ErrorCode)
			}
		})
	}
	r, p := f.Cases[0].Input.native()
	invalid := []Raster{r, r, r, r, r, r}
	invalid[0].Width = int(^uint(0) >> 1)
	invalid[1].Height = -1
	invalid[2].Indices = nil
	invalid[3].Palette = nil
	invalid[4].Mask = []byte{1}
	invalid[5].Width = 16384
	invalid[5].Height = 16384
	for i, bad := range invalid {
		w := &writeProbe{}
		if e := WritePlanar(context.Background(), w, bad, p, "row-interleaved"); e == nil || w.calls != 0 {
			t.Error("invalid input wrote output", i, e, w.calls)
		}
	}
}

type writeProbe struct {
	calls int
	err   error
	short bool
}

func (w *writeProbe) Write(p []byte) (int, error) {
	w.calls++
	if w.err != nil {
		return 0, w.err
	}
	if w.short {
		return len(p) - 1, nil
	}
	return len(p), nil
}
func TestPlanarCancellationAndWriterFailure(t *testing.T) {
	f := fixture(t)
	r, p := f.Cases[4].Input.native()
	sentinel := errors.New("writer unavailable")
	for _, w := range []*writeProbe{{err: sentinel}, {short: true}} {
		e := WritePlanar(context.Background(), w, r, p, "row-interleaved")
		if w.err != nil && !errors.Is(e, sentinel) || w.short && !errors.Is(e, io.ErrShortWrite) {
			t.Error("lost output failure", e)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w := &writeProbe{}
	if e := WritePlanar(ctx, w, r, p, "row-interleaved"); !errors.Is(e, context.Canceled) || w.calls != 0 {
		t.Error("cancelled input produced bytes", e, w.calls)
	}
	if e := WritePlanar(nil, w, r, p, "row-interleaved"); e == nil || w.calls != 0 {
		t.Error("nil context accepted", e)
	}
	if e := WritePlanar(context.Background(), w, r, p, "bad"); e == nil || w.calls != 0 {
		t.Error("unknown layout wrote output", e)
	}
	ctx, cancel = context.WithCancel(context.Background())
	visits := 0
	if e := WalkRows(ctx, r, p, "row-interleaved", func([]byte) error { visits++; cancel(); return nil }); !errors.Is(e, context.Canceled) || visits != 1 {
		t.Error("cancellation not observed between borrowed rows", e, visits)
	}
}
