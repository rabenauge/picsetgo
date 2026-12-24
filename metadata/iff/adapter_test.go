package iff_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/iff"
)

func chunk(id string, data []byte, pad byte) []byte {
	p := binary.BigEndian.AppendUint32([]byte(id), uint32(len(data)))
	p = append(p, data...)
	if len(data)%2 != 0 {
		p = append(p, pad)
	}
	return p
}

func form(kind string, chunks ...[]byte) []byte {
	body := []byte(kind)
	for _, c := range chunks {
		body = append(body, c...)
	}
	return chunk("FORM", body, 0)
}

func bitmapHeader() []byte {
	b := make([]byte, 20)
	binary.BigEndian.PutUint16(b, 23)
	binary.BigEndian.PutUint16(b[2:], 4)
	b[8], b[10] = 2, 1
	return chunk("BMHD", b, 0)
}

func registry(t *testing.T) *metadata.Registry {
	t.Helper()
	r := new(metadata.Registry)
	if err := r.Register(iff.Adapter{}); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestVariantsRoundTrip(t *testing.T) {
	for _, kind := range []string{"ILBM", "ACBM", "PBM "} {
		t.Run(kind, func(t *testing.T) {
			id := "BODY"
			if kind == "ACBM" {
				id = "ABIT"
			}
			raster := chunk(id, []byte{0xa1, 0x7f, 0xb3}, 0x44)
			unknown := chunk("PRIV", []byte{0, 0xff, 7}, 0xc3)
			text := chunk("TEXT", []byte{0xe9}, 0xea)
			annot := chunk("ANNO", []byte{0x80}, 0xaf)
			comment := chunk("ANNO", []byte("first"), 0xb1)
			sub := form("TEST", form("ILBM", chunk("NAME", []byte("nested"), 0)))
			base := form(kind, bitmapHeader(), chunk("NAME", []byte("old"), 0xaa), unknown, annot, comment, text, sub, raster)
			r := registry(t)
			ctx := context.Background()
			var out bytes.Buffer
			if err := r.Update(ctx, "iff", bytes.NewReader(base), &out, nil); err != nil || !bytes.Equal(base, out.Bytes()) {
				t.Fatalf("no-op round trip: %v", err)
			}
			out.Reset()
			p := metadata.Patch{
				{Op: metadata.Remove, Field: metadata.Title},
				{Op: metadata.Add, Field: metadata.Comments, Values: []string{"extra\nline"}},
				{Op: metadata.Set, Field: metadata.Authors, Values: []string{""}},
			}
			if err := r.Update(ctx, "iff", bytes.NewReader(base), &out, p); err != nil {
				t.Fatal(err)
			}
			want := form(kind, bitmapHeader(), unknown, annot, comment, chunk("ANNO", []byte("extra\nline"), 0), text, sub, chunk("AUTH", nil, 0), raster)
			if !bytes.Equal(want, out.Bytes()) {
				t.Fatalf("changed other chunks, size or padding:\n got %x\nwant %x", out.Bytes(), want)
			}
			m, err := r.Read(ctx, "iff", &out)
			if err != nil {
				t.Fatal(err)
			}
			if m.Width != 23 || m.Height != 4 || m.Variant != strings.TrimSpace(kind) || len(m.FrameFields) != 0 ||
				!slices.Equal(m.Fields[metadata.Comments], []string{"first", "extra\nline"}) ||
				!slices.Equal(m.Fields[metadata.Authors], []string{""}) || len(m.Fields) != 2 || len(m.Warnings) == 0 {
				t.Fatalf("read: %+v", m)
			}
			if len(m.Native) != 6 || m.Native[1].Name != "ANNO" || !bytes.Equal(m.Native[1].Data, []byte{0x80}) ||
				m.Native[4].Name != "TEXT" || !bytes.Equal(m.Native[4].Data, []byte{0xe9}) {
				t.Fatalf("native: %+v", m.Native)
			}
		})
	}
}

func TestAnimationScopes(t *testing.T) {
	name := func(v string) []byte { return chunk("NAME", []byte(v), 0) }
	image := chunk("BODY", []byte{2, 1, 9}, 0xbe)
	delta := chunk("DLTA", []byte{4, 5, 6}, 0xef)
	af := chunk("ANHD", make([]byte, 40), 0)
	audio := form("8SVX", name("audio"))
	frame0 := form("ILBM", bitmapHeader(), name("first"), image)
	frame1 := form("ILBM", af, name("second"), delta)
	index := 1
	data := form("ANIM", name("global"), audio, frame0, frame1)
	r := registry(t)
	ctx := context.Background()
	var out bytes.Buffer
	err := r.Update(ctx, "iff", bytes.NewReader(data), &out, metadata.Patch{
		{Op: metadata.Remove, Field: metadata.Title},
		{Op: metadata.Set, Field: metadata.Title, Frame: &index, Values: []string{"longer title"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := form("ANIM", audio, frame0, form("ILBM", af, name("longer title"), delta))
	if !bytes.Equal(want, out.Bytes()) {
		t.Fatalf("got %x, want %x", out.Bytes(), want)
	}
	m, err := r.Read(ctx, "iff", &out)
	if err != nil {
		t.Fatal(err)
	}
	if m.Width != 23 || m.Height != 4 || len(m.Fields) != 0 || len(m.FrameFields) != 2 ||
		!slices.Equal(m.FrameFields[0][metadata.Title], []string{"first"}) || !slices.Equal(m.FrameFields[1][metadata.Title], []string{"longer title"}) ||
		len(m.Native) != 4 || m.Native[0].Frame == nil || *m.Native[0].Frame != 0 || m.Native[3].Frame == nil || *m.Native[3].Frame != 1 {
		t.Fatalf("read ANIM: %+v", m)
	}
}

func TestValidation(t *testing.T) {
	r := registry(t)
	for _, v := range []string{"Björk", "a\x00b", "a\rb", "a\tb", strings.Repeat("x", 256)} {
		p := metadata.Patch{{Op: metadata.Set, Field: metadata.Authors, Values: []string{v}}}
		if err := r.Validate("iff", p); !errors.Is(err, metadata.ErrInvalidPatch) {
			t.Errorf("Validate(%q): %v", v, err)
		}
	}
	ctx := context.Background()
	input := form("ILBM", bitmapHeader(), chunk("BODY", nil, 0))
	index := 0
	var out bytes.Buffer
	if err := r.Update(ctx, "iff", bytes.NewReader(input), &out, metadata.Patch{{Op: metadata.Remove, Field: metadata.Title, Frame: &index}}); !errors.Is(err, metadata.ErrInvalidPatch) || out.Len() != 0 {
		t.Fatalf("frame update on still: %v, %d bytes", err, out.Len())
	}
	for _, data := range [][]byte{
		input[:len(input)-1],
		append(slices.Clone(input), 0),
		form("ILBM", []byte("BAD")),
		form("ILBM", []byte("NAME\x00\x00\x00\x01a")),
		form("ILBM", chunk("BMHD", []byte{1, 2}, 0)),
		form("ANIM", form("ILBM", []byte("DLTA\xff\xff\xff\xff"))),
		form("ILBM", form("TEST", []byte("broken"))),
		form("WAVE"),
	} {
		out.Reset()
		if _, err := r.Read(ctx, "iff", bytes.NewReader(data)); err == nil {
			t.Errorf("Read accepted %x", data)
		}
		if err := r.Update(ctx, "iff", bytes.NewReader(data), &out, nil); err == nil || out.Len() != 0 {
			t.Errorf("Rewrite(%x): err=%v written=%d", data, err, out.Len())
		}
	}
}

func FuzzIFFNoop(f *testing.F) {
	f.Add(form("ANIM", form("ILBM", bitmapHeader(), chunk("BODY", []byte{1}, 0x7f))))
	f.Add(form("ILBM", chunk("ANNO", []byte{0xe9}, 0)))
	f.Fuzz(func(t *testing.T, data []byte) {
		ctx := context.Background()
		a := iff.Adapter{}
		var out bytes.Buffer
		if err := a.Rewrite(ctx, bytes.NewReader(data), &out, nil); err != nil {
			return
		}
		if !bytes.Equal(out.Bytes(), data) {
			t.Fatal("no-op changed input")
		}
		if _, err := a.Read(ctx, bytes.NewReader(data)); err != nil {
			t.Fatal(err)
		}
	})
}

func TestSetRepeatedComments(t *testing.T) {
	first := chunk("ANNO", []byte("one"), 0xef)
	other := chunk("DATA", []byte("X"), 0xa5)
	second := chunk("ANNO", []byte("two"), 0x9a)
	body := chunk("BODY", []byte{0}, 0x40)
	base := form("ILBM", bitmapHeader(), first, other, second, body)
	p := metadata.Patch{{Op: metadata.Set, Field: metadata.Comments, Values: []string{"one", "new", ""}}}
	var out bytes.Buffer
	r := registry(t)
	if err := r.Update(context.Background(), "iff", bytes.NewReader(base), &out, p); err != nil {
		t.Fatal(err)
	}
	want := form("ILBM", bitmapHeader(), first, other, chunk("ANNO", []byte("new"), 0x9a), chunk("ANNO", nil, 0), body)
	if !bytes.Equal(out.Bytes(), want) {
		t.Fatal("Set should retain existing positions and available pad bytes")
	}
}

func TestILBMFinalBodyPadOutsideForm(t *testing.T) {
	data, err := os.ReadFile("../../testimgs/iff/24.iff")
	if err != nil {
		t.Fatal(err)
	}
	r := registry(t)
	var out bytes.Buffer
	if err := r.Update(t.Context(), "iff", bytes.NewReader(data), &out, nil); err != nil || !bytes.Equal(data, out.Bytes()) {
		t.Fatalf("no-op: %v", err)
	}
	out.Reset()
	p := metadata.Patch{{Field: metadata.Title, Op: metadata.Set, Values: []string{"Landscape"}}}
	if err := r.Update(t.Context(), "iff", bytes.NewReader(data), &out, p); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(out.Bytes(), data[40:]) {
		t.Fatal("BODY or padding changed")
	}
	m, err := r.Read(t.Context(), "iff", bytes.NewReader(out.Bytes()))
	if err != nil || !slices.Equal(m.Fields[metadata.Title], []string{"Landscape"}) {
		t.Fatalf("read: %v %v", m, err)
	}
	if _, err := r.Read(t.Context(), "iff", bytes.NewReader(data[:len(data)-1])); err == nil {
		t.Fatal("missing pad accepted")
	}
}

func TestAspectRatioEdit(t *testing.T) {
	r := registry(t)
	body := chunk("BODY", []byte{1, 2, 3}, 0xab)
	input := form("ILBM", bitmapHeader(), body)
	var out bytes.Buffer
	patch := metadata.Patch{{Op: metadata.Set, Field: "pixelAspectRatio", Values: []string{"10:11"}}}
	if err := r.Update(t.Context(), "iff", bytes.NewReader(input), &out, patch); err != nil {
		t.Fatal(err)
	}
	want := bytes.Clone(input)
	want[34], want[35] = 10, 11
	if !bytes.Equal(want, out.Bytes()) {
		t.Fatal("unexpected BMHD edit")
	}
	m, err := r.Read(t.Context(), "iff", &out)
	if err != nil || !slices.Equal(m.Fields["pixelAspectRatio"], []string{"10:11"}) {
		t.Fatalf("roundtrip: %+v %v", m, err)
	}
	for _, value := range []string{"0:1", "1:256", "0", "1:-1"} {
		patch[0].Values[0] = value
		if err := r.Validate("iff", patch); !errors.Is(err, metadata.ErrInvalidPatch) {
			t.Errorf("accepted %q: %v", value, err)
		}
	}
}

func TestANIMAspectRatioIsGlobal(t *testing.T) {
	r := registry(t)
	first := form("ILBM", bitmapHeader(), chunk("BODY", []byte{1, 2}, 0))
	next := form("ILBM", chunk("DLTA", []byte{3, 4}, 0))
	input := form("ANIM", first, next)
	var out bytes.Buffer
	patch := metadata.Patch{{Op: metadata.Set, Field: metadata.PixelAspectRatio, Values: []string{"5:6"}}}
	if err := r.Update(t.Context(), "iff", bytes.NewReader(input), &out, patch); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(out.Bytes(), next) {
		t.Fatal("modified delta frame")
	}
	m, err := r.Read(t.Context(), "iff", &out)
	if err != nil || !slices.Equal(m.Fields[metadata.PixelAspectRatio], []string{"5:6"}) {
		t.Fatalf("ANIM aspect ratio: %+v %v", m, err)
	}
	frame := 1
	patch[0].Frame = &frame
	if err := r.Validate("iff", patch); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatalf("accepted frame-specific aspect ratio: %v", err)
	}
}

func TestPrivacyANIMScopes(t *testing.T) {
	r := registry(t)
	author := chunk("AUTH", []byte("private"), 0)
	note := chunk("ANNO", []byte("private"), 0)
	rights := chunk("(c) ", []byte("CC0"), 0)
	body := chunk("BODY", []byte{1, 2, 3}, 0)
	input := form("ANIM", note, rights, author, form("ILBM", bitmapHeader(), note, rights, body), form("ILBM", author, body))
	want := form("ANIM", rights, form("ILBM", bitmapHeader(), rights, body), form("ILBM", body))
	var dst bytes.Buffer
	if err := r.Sanitize(t.Context(), "iff", bytes.NewReader(input), &dst, metadata.StripMetadata|metadata.KeepCopyright); err != nil || !bytes.Equal(dst.Bytes(), want) {
		t.Fatal(err)
	}
}

func TestIFFTechnicalModes(t *testing.T) {
	for _, tc := range []struct {
		planes byte
		mode   uint32
		model  string
	}{{2, 4, "Indexed"}, {6, 0x84, "EHB"}, {6, 0x804, "HAM6"}, {8, 0x804, "HAM8"}} {
		bmhd := bitmapHeader()
		bmhd[16] = tc.planes
		src := form("ILBM", chunk("CAMG", binary.BigEndian.AppendUint32(nil, tc.mode), 0), bmhd)
		m, err := (iff.Adapter{}).Read(t.Context(), bytes.NewBuffer(src))
		if err != nil || m.Technical.ColorModel != tc.model || m.Technical.BitDepth != int(tc.planes) || m.Technical.Interlaced == nil || !*m.Technical.Interlaced || m.Technical.FileSize != int64(len(src)) {
			t.Fatal(tc, m, err)
		}
	}
}

func TestANIMTiming(t *testing.T) {
	h := make([]byte, 40)
	h[0], h[17], h[18] = 5, 3, 1
	body, delta := chunk("BODY", []byte{2, 3, 4}, 0x71), chunk("DLTA", []byte{7, 8, 9}, 0x88)
	src := form("ANIM", form("ILBM", bitmapHeader(), body), form("ILBM", chunk("ANHD", h, 0), chunk("NAME", []byte("old"), 0), delta))
	r := registry(t)
	var out bytes.Buffer
	p := metadata.Patch{{Frame: new(0), Field: "frameDuration", Op: metadata.Set, Values: []string{"200"}}, {Frame: new(1), Field: "title", Op: metadata.Set, Values: []string{"next"}}}
	if err := r.Update(t.Context(), "iff", bytes.NewReader(src), &out, p); err != nil {
		t.Fatal(err)
	}
	h[13] = 12
	if !bytes.Contains(out.Bytes(), chunk("ANHD", h, 0)) || !bytes.Contains(out.Bytes(), body) || !bytes.Contains(out.Bytes(), delta) {
		t.Fatal("absolute time or raster changed incorrectly")
	}
	m, err := r.Read(t.Context(), "iff", &out)
	if err != nil {
		t.Fatal(err)
	}
	a := m.Animation
	if a == nil || a.Duration != 250 || a.FrameCount != 2 || a.FrameNames[1] != "next" || a.FrameMetadata[1].Fields[metadata.Title][0] != "next" {
		t.Fatal(a)
	}
}

func TestRetimingPreservesANIMOrigin(t *testing.T) {
	header := func(start, duration uint32) []byte {
		b := make([]byte, 40)
		binary.BigEndian.PutUint32(b[10:], start)
		binary.BigEndian.PutUint32(b[14:], duration)
		return chunk("ANHD", b, 0)
	}
	src := form("ANIM", form("ILBM", header(30, 6), bitmapHeader(), chunk("BODY", nil, 0)), form("ILBM", header(36, 6), chunk("DLTA", nil, 0)))
	var out bytes.Buffer
	if err := registry(t).Update(t.Context(), "iff", bytes.NewReader(src), &out, metadata.Patch{{Frame: new(0), Field: "frameDuration", Op: metadata.Set, Values: []string{"200"}}}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out.Bytes(), header(30, 12)) || !bytes.Contains(out.Bytes(), header(42, 6)) {
		t.Error("lost absolute time origin")
	}
}

func TestWrappedANIMInitialBitmap(t *testing.T) {
	bitmap := form("ILBM", bitmapHeader(), chunk("BODY", []byte{1, 2}, 0))
	src := form("ANIM", form("ILBM", bitmap))
	r := registry(t)
	var out bytes.Buffer
	if err := r.Update(t.Context(), "iff", bytes.NewReader(src), &out, metadata.Patch{{Field: "frameDuration", Op: metadata.Set, Values: []string{"1/60s"}}}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out.Bytes(), bitmap) {
		t.Fatal("nested bitmap changed")
	}
	m, err := r.Read(t.Context(), "iff", &out)
	if err != nil || m.Animation == nil || m.Animation.CanvasWidth != 23 || m.Animation.CanvasHeight != 4 || m.Animation.FrameMetadata[0].Ticks != 1 {
		t.Fatal(m, err)
	}
}

func TestFrameSourcesAreScoped(t *testing.T) {
	name := func(v string) []byte { return chunk("NAME", []byte(v), 0) }
	data := form("ANIM", name("global"), form("ILBM", bitmapHeader(), name("first"), name(""), chunk("BODY", []byte{2, 1, 9}, 0)))
	m, err := registry(t).Read(t.Context(), "iff", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if s := m.SourcesFor(metadata.Title); len(s) != 1 || s[0].Values[0] != "global" || len(m.Conflicts) != 0 {
		t.Fatal(s, m.Conflicts)
	}
	s := m.FrameSources[0][metadata.Title]
	if len(s) != 2 || !s[0].Selected || s[0].Values[0] != "" || s[1].Values[0] != "first" ||
		s[0].Name != "NAME" || !slices.Equal(m.FrameConflicts[0], []metadata.Field{metadata.Title}) {
		t.Fatal(s, m.FrameConflicts)
	}
}

func TestDirectIFFMetadata(t *testing.T) {
	r := registry(t)
	for _, kind := range []string{"RGBN", "RGB8", "DEEP"} {
		t.Run(kind, func(t *testing.T) {
			hdr := make([]byte, 20)
			hdr[1], hdr[3], hdr[8], hdr[10], hdr[14], hdr[15] = 2, 1, 25, 4, 1, 2
			bits := 25
			if kind == "RGBN" {
				hdr[8] = 13
				bits = 13
			}
			head := chunk("BMHD", hdr, 0)
			id := "BODY"
			if kind == "DEEP" {
				bits = 32
				head = chunk("DGBL", []byte{0, 80, 0, 40, 0, 1, 1, 2}, 0)
				head = append(head, chunk("DLOC", []byte{0, 2, 0, 1, 0, 1, 0, 2}, 0)...)
				head = append(head, chunk("DPEL", []byte{0, 0, 0, 4, 0, 1, 0, 8, 0, 2, 0, 8, 0, 3, 0, 8, 0, 4, 0, 8}, 0)...)
				id = "DBOD"
			}
			raster := chunk(id, []byte{0xff, 1, 2, 3, 4}, 0x9a)
			b := form(kind, head, chunk("AUTH", []byte("Author"), 0), raster)
			m, err := r.Read(t.Context(), "iff", bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			if m.Variant != kind || m.Width != 2 || m.Height != 1 || m.Technical.BitsPerPixel != bits || m.Technical.HasAlpha == nil || !*m.Technical.HasAlpha || m.Technical.Compression == "" || m.Fields[metadata.Authors][0] != "Author" || m.Fields[metadata.PixelAspectRatio][0] != "1:2" {
				t.Fatalf("metadata %+v %+v", m, m.Technical)
			}
			components := m.Retro.NativeComponents
			if c := components[len(components)-1]; c.Name != id || c.NativeIndex != nil || *c.Size != 5 {
				t.Fatalf("bad component %+v", c)
			}
			var out bytes.Buffer
			patch := metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"New"}}, {Op: metadata.Set, Field: metadata.PixelAspectRatio, Values: []string{"3:4"}}}
			if err := r.Update(t.Context(), "iff", bytes.NewReader(b), &out, patch); err != nil {
				t.Fatal(err)
			}
			if !bytes.HasSuffix(out.Bytes(), raster) {
				t.Fatal("changed raster or padding")
			}
			m, err = r.Read(t.Context(), "iff", &out)
			if err != nil || m.Fields[metadata.Title][0] != "New" || m.Fields[metadata.PixelAspectRatio][0] != "3:4" {
				t.Fatalf("metadata %+v %v", m, err)
			}
		})
	}
}

func TestRGB8ADProMetadata(t *testing.T) {
	raster := chunk("BODY", []byte{1, 2, 3, 2}, 0)
	b := form("RGB8", bitmapHeader(), chunk("ANNO", []byte("ADPro\x00\x00"), 42), raster)
	binary.BigEndian.PutUint32(b[4:], uint32(len(b)-4))
	r := registry(t)
	m, err := r.Read(t.Context(), "iff", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Fields[metadata.Comments], []string{"ADPro"}) || !bytes.Equal(m.Native[1].Data, []byte("ADPro\x00\x00")) {
		t.Fatalf("comments %+v, native %+v", m.Fields, m.Native)
	}
	var out bytes.Buffer
	if err := r.Update(t.Context(), "iff", bytes.NewReader(b), &out, nil); err != nil || !bytes.Equal(out.Bytes(), b) {
		t.Fatalf("no-op %v", err)
	}
}
