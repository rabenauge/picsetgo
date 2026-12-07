package amigaplanar_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"io"
	"testing"

	"github.com/rabenauge/picsetgo"
	planar "github.com/rabenauge/picsetgo/formats/amigaplanar"
	"github.com/rabenauge/picsetgo/formats/amigaraw"
	"github.com/rabenauge/picsetgo/formats/iff"
)

type encodingCase struct {
	Name, Compression string
	Input             struct {
		ModeID  string
		Profile struct {
			Hardware, VideoStandard string
			Interlaced              bool
		}
		Width, Height, Planes int
		Palette               []struct{ R, G, B byte }
		Indices, Mask         []byte
		CAMG                  uint32
		TransparentColor      uint16
		Preserved             []struct {
			ID   string
			Data []byte
		}
	}
	ILBM, RowInterleaved, PlaneMajor []byte
	Decoded                          struct{ RGBA []byte }
	OriginalExpected                 struct {
		ILBM []byte
		CAMG uint32
	}
}

func encodingFixture(t *testing.T) []encodingCase {
	t.Helper()
	var fixture struct{ Cases []encodingCase }
	loadReference(t, "ts-amiga-exchange.json", &fixture)
	if len(fixture.Cases) != 341 {
		t.Fatal("actual encoding fixture")
	}
	return fixture.Cases
}
func (c encodingCase) raster() (planar.Raster, planar.Profile) {
	p := c.Input
	colors := make([]color.NRGBA, len(p.Palette))
	for i, v := range p.Palette {
		colors[i] = color.NRGBA{R: v.R, G: v.G, B: v.B, A: 255}
	}
	sections := make([]planar.Chunk, len(p.Preserved))
	for i, s := range p.Preserved {
		sections[i] = planar.Chunk{ID: s.ID, Data: s.Data}
	}
	return planar.Raster{Width: p.Width, Height: p.Height, Planes: p.Planes, Palette: colors, Indices: p.Indices, Mask: p.Mask, CAMG: p.CAMG, TransparentColor: p.TransparentColor, Preserved: sections}, planar.Profile{ModeID: p.ModeID, Hardware: p.Profile.Hardware, VideoStandard: p.Profile.VideoStandard, Interlaced: p.Profile.Interlaced}
}
func chunks(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	if len(data) < 12 || string(data[:4]) != "FORM" || string(data[8:12]) != "ILBM" || int(binary.BigEndian.Uint32(data[4:8]))+8 != len(data) {
		t.Fatal("invalid complete FORM output")
	}
	out := map[string][]byte{}
	for offset := 12; offset < len(data); {
		if len(data)-offset < 8 {
			t.Fatal("short chunk")
		}
		id := string(data[offset : offset+4])
		n := int(binary.BigEndian.Uint32(data[offset+4 : offset+8]))
		next := offset + 8 + n + n%2
		if next > len(data) {
			t.Fatal("chunk exceeds FORM")
		}
		out[id] = data[offset+8 : offset+8+n]
		offset = next
	}
	return out
}
func TestAmigaContainerActualReferenceExchange(t *testing.T) {
	for _, c := range encodingFixture(t) {
		t.Run(c.Name, func(t *testing.T) {
			// Retain the installed Original bytes and verify that only CAMG was
			// corrected. Independent literal ModeID tests check the new values.
			before := chunks(t, c.OriginalExpected.ILBM)["CAMG"]
			if len(before) != 4 || binary.BigEndian.Uint32(before) != c.OriginalExpected.CAMG {
				t.Fatal("missing original CAMG evidence")
			}
			restored := bytes.Clone(c.ILBM)
			copy(chunks(t, restored)["CAMG"], before)
			if !bytes.Equal(restored, c.OriginalExpected.ILBM) {
				t.Fatal("reference correction changed bytes outside CAMG")
			}
			r, p := c.raster()
			var out bytes.Buffer
			if e := iff.EncodeIndexedContext(context.Background(), &out, r, p, c.Compression); e != nil {
				t.Fatal(e)
			}
			if c.Compression == "none" {
				if !bytes.Equal(out.Bytes(), c.ILBM) {
					t.Fatal("uncompressed bytes differ from corrected reference")
				}
			} else {
				got, want := chunks(t, out.Bytes()), chunks(t, c.ILBM)
				for _, id := range []string{"BMHD", "CMAP", "CAMG", "ANNO"} {
					if !bytes.Equal(got[id], want[id]) {
						t.Error("compressed container metadata changed", id)
					}
				}
				decoded, e := (iff.Decoder{}).Decode(out.Bytes())
				if e != nil {
					t.Fatal(e)
				}
				if decoded.Bounds() != image.Rect(0, 0, r.Width, r.Height) {
					t.Fatal("decoded bounds changed")
				}
				rgba := make([]byte, 0, r.Width*r.Height*4)
				for y := 0; y < r.Height; y++ {
					for x := 0; x < r.Width; x++ {
						c := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
						rgba = append(rgba, c.R, c.G, c.B, c.A)
					}
				}
				if !bytes.Equal(rgba, c.Decoded.RGBA) {
					t.Error("compressed output does not render like actual Original")
				}
			}
			for _, v := range []struct {
				layout string
				want   []byte
			}{{"row-interleaved", c.RowInterleaved}, {"plane-major", c.PlaneMajor}} {
				out.Reset()
				if e := amigaraw.EncodeContext(context.Background(), &out, r, p, v.layout); e != nil || !bytes.Equal(out.Bytes(), v.want) {
					t.Fatal("raw encoding differs", v.layout, e)
				}
			}
		})
	}
}

type countOutput struct {
	calls int
	short bool
}

func (w *countOutput) Write(p []byte) (int, error) {
	w.calls++
	if w.short {
		return len(p) - 1, nil
	}
	return len(p), nil
}
func TestAmigaContainerValidationBeforeOutputAndCancellation(t *testing.T) {
	r, p := encodingFixture(t)[0].raster()
	bad := r
	bad.Planes = 9
	w := &countOutput{}
	if e := iff.EncodeIndexedContext(context.Background(), w, bad, p, "none"); e == nil || w.calls != 0 {
		t.Error("invalid indexed output published bytes", e, w.calls)
	}
	if e := iff.EncodeIndexedContext(context.Background(), w, r, p, "unknown"); e == nil || w.calls != 0 {
		t.Error("unknown compression wrote header", e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e := iff.EncodeIndexedContext(ctx, w, r, p, "none"); e != context.Canceled || w.calls != 0 {
		t.Error("cancelled container wrote output", e)
	}
	short := &countOutput{short: true}
	if e := iff.EncodeIndexedContext(context.Background(), short, r, p, "none"); e != io.ErrShortWrite {
		t.Error("container ignored short write", e)
	}
	bad = r
	bad.Preserved = []planar.Chunk{{ID: "BODY", Data: []byte{0}}}
	w = &countOutput{}
	if e := iff.EncodeIndexedContext(context.Background(), w, bad, p, "none"); e == nil || w.calls != 0 {
		t.Error("conflicting preserved BODY accepted", e)
	}
}
func TestAmigaContainerRegisteredExplicitProfilesAndExactPixels(t *testing.T) {
	pal := color.Palette{color.NRGBA{A: 255}, color.NRGBA{R: 85, G: 170, B: 255, A: 255}}
	img := image.NewPaletted(image.Rect(3, 5, 644, 7), pal)
	for i := range img.Pix {
		img.Pix[i] = byte(i % 2)
	}
	var out bytes.Buffer
	options := &picsetgo.ILBMEncodeOptions{ModeID: "ecs-superhires-indexed", Hardware: "ecs", VideoStandard: "ntsc", Interlaced: true, Compression: "byterun1", Planes: 2}
	if e := (iff.Encoder{}).Encode(&out, &picsetgo.Image{Image: img}, options); e != nil {
		t.Fatal("registered explicit mode failed", e)
	}
	header := chunks(t, out.Bytes())["BMHD"]
	if header[8] != 2 || header[14] != 11 || header[15] != 26 || binary.BigEndian.Uint16(header[16:18]) != 1280 || binary.BigEndian.Uint16(header[18:20]) != 400 {
		t.Error("registered encoder ignored profile")
	}
	for _, bad := range []color.NRGBA{{R: 1, A: 255}, {R: 85, A: 77}} {
		rgba := image.NewNRGBA(image.Rect(0, 0, 1, 1))
		rgba.SetNRGBA(0, 0, bad)
		out.Reset()
		if e := (iff.Encoder{}).Encode(&out, &picsetgo.Image{Image: rgba}, options); e == nil || out.Len() != 0 {
			t.Error("implicit lossy conversion or partial alpha accepted", bad, e)
		}
	}
}

func TestAmigaContainerNilOwnersAndUnusedPaletteAlpha(t *testing.T) {
	profile := planar.Profile{ModeID: "ocs-indexed"}
	for _, entry := range []struct {
		name string
		call func() error
	}{
		{"nil-image", func() error { _, e := planar.PrepareContext(context.Background(), nil, nil, profile, 0); return e }},
		{"typed-nil-image", func() error {
			_, e := planar.PrepareContext(context.Background(), (*image.NRGBA)(nil), nil, profile, 0)
			return e
		}},
		{"nil-registered-image", func() error {
			return (iff.Encoder{}).Encode(io.Discard, nil, &picsetgo.ILBMEncodeOptions{ModeID: "ocs-indexed"})
		}},
	} {
		t.Run(entry.name, func(t *testing.T) {
			defer func() {
				if value := recover(); value != nil {
					t.Error("public encoder panicked", value)
				}
			}()
			if e := entry.call(); e == nil {
				t.Error("invalid image owner accepted")
			}
		})
	}
	for _, entry := range []struct {
		name  string
		alpha byte
	}{{"transparent-register", 0}, {"partial-unused-register", 77}} {
		t.Run(entry.name, func(t *testing.T) {
			alpha := entry.alpha
			img := image.NewPaletted(image.Rect(0, 0, 2, 1), color.Palette{color.NRGBA{A: 255}, color.NRGBA{R: 17, A: 255}, color.NRGBA{B: 17, A: alpha}})
			img.Pix[1] = 1
			var out bytes.Buffer
			if e := (iff.Encoder{}).Encode(&out, &picsetgo.Image{Image: img}, &picsetgo.ILBMEncodeOptions{ModeID: "ocs-indexed"}); e != nil {
				t.Error("unused RGB register alpha cannot alter visible transparency", e)
				return
			}
			if !bytes.Equal(chunks(t, out.Bytes())["CMAP"], []byte{0, 0, 0, 17, 0, 0, 0, 0, 17}) {
				t.Error("unused palette register lost hidden RGB")
			}
		})
	}
}

func TestAmigaContainerExactShortEHBPublicConsumers(t *testing.T) {
	ctx := context.Background()
	profile := planar.Profile{ModeID: "ocs-ehb"}
	short := []color.NRGBA{{A: 255}, {R: 255, A: 255}}
	want := color.NRGBA{R: 127, A: 255}
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img.SetNRGBA(0, 0, want)
	if _, e := planar.PrepareContext(ctx, img, short, profile, 0); e == nil {
		t.Error("exact preparation accepted an incompatible short half-bright pixel")
	}
	var invalid bytes.Buffer
	if e := (iff.Encoder{}).Encode(&invalid, &picsetgo.Image{Image: img}, &picsetgo.ILBMEncodeOptions{ModeID: "ocs-ehb", Palette: short}); e == nil || invalid.Len() != 0 {
		t.Error("registered exact encoder changed a short EHB pixel or wrote partial output", e)
	}
	full := make([]color.NRGBA, 32)
	for i := range full {
		full[i].A = 255
	}
	full[1] = short[1]
	raster, e := planar.PrepareContext(ctx, img, full, profile, 0)
	if e != nil {
		t.Fatal("known32base target rejected", e)
	}
	for _, kind := range []string{"indexed", "registered", "raw"} {
		var out bytes.Buffer
		switch kind {
		case "indexed":
			e = iff.EncodeIndexedContext(ctx, &out, raster, profile, "none")
		case "registered":
			e = (iff.Encoder{}).Encode(&out, &picsetgo.Image{Image: img}, &picsetgo.ILBMEncodeOptions{ModeID: "ocs-ehb", Palette: full})
		case "raw":
			e = amigaraw.EncodeContext(ctx, &out, raster, profile, "row-interleaved")
		}
		if e != nil {
			t.Fatal(kind, e)
		}
		var got color.NRGBA
		if kind == "raw" {
			decoded, e := amigaraw.DecodeContext(ctx, out.Bytes(), amigaraw.Options{Width: 1, Height: 1, Planes: 6, ModeID: "ocs-ehb", Palette: full})
			if e != nil {
				t.Fatal(e)
			}
			got = decoded.Pixels.NRGBAAt(0, 0)
		} else {
			decoded, e := (iff.Decoder{}).Decode(out.Bytes())
			if e != nil {
				t.Fatal(e)
			}
			got = color.NRGBAModel.Convert(decoded.At(0, 0)).(color.NRGBA)
		}
		if got != want {
			t.Error("known full palette changed exact current pixel", kind, got, want)
		}
	}
}

func TestAmigaExactTargetRejectsMissingSourcePaletteEntry(t *testing.T) {
	source := image.NewPaletted(image.Rect(3, 5, 4, 6), color.Palette{color.NRGBA{A: 255}})
	source.Pix[0] = 1
	target := []color.NRGBA{{A: 255}}
	for _, explicit := range []bool{false, true} {
		t.Run(fmt.Sprint(explicit), func(t *testing.T) {
			defer func() {
				if value := recover(); value != nil {
					t.Fatalf("invalid source palette index panicked: %v", value)
				}
			}()
			var palette []color.NRGBA
			if explicit {
				palette = target
			}
			if _, err := planar.PrepareContext(context.Background(), source, palette, planar.Profile{}, 0); err == nil {
				t.Error("missing source register accepted")
			}
			var out bytes.Buffer
			if err := (iff.Encoder{}).Encode(&out, &picsetgo.Image{Image: source}, &picsetgo.ILBMEncodeOptions{ModeID: "ocs-indexed", Palette: palette}); err == nil || out.Len() != 0 {
				t.Errorf("invalid source wrote %d bytes: %v", out.Len(), err)
			}
		})
	}
}
