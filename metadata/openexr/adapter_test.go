package openexr_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/openexr"
)

var le = binary.LittleEndian

func words(values ...uint32) []byte {
	var b []byte
	for _, v := range values {
		b = le.AppendUint32(b, v)
	}
	return b
}

func attr(name, kind string, value []byte) []byte {
	b := []byte(name + "\x00" + kind + "\x00")
	b = le.AppendUint32(b, uint32(len(value)))
	return append(b, value...)
}

func baseHeader(w, h uint32, compression byte) []byte {
	var b []byte
	for _, a := range [][]byte{
		attr("channels", "chlist", append(append([]byte("Y\x00"), words(1, 0, 1, 1)...), 0)),
		attr("compression", "compression", []byte{compression}),
		attr("dataWindow", "box2i", words(0, 0, w-1, h-1)),
		attr("displayWindow", "box2i", words(0, 0, w-1, h-1)),
		attr("lineOrder", "lineOrder", []byte{0}),
		attr("pixelAspectRatio", "float", words(0x3f800000)),
		attr("screenWindowCenter", "v2f", words(0, 0)),
		attr("screenWindowWidth", "float", words(0x3f800000)),
	} {
		b = append(b, a...)
	}
	return b
}

func exrFile(flags uint32, header []byte, chunks [][]byte, order []int) (data []byte, table, pixels int) {
	data = append(words(20000630, 2|flags), header...)
	data = append(data, 0)
	table = len(data)
	data = append(data, make([]byte, len(chunks)*8)...)
	pixels = len(data)
	for _, i := range order {
		le.PutUint64(data[table+8*i:], uint64(len(data)))
		data = append(data, chunks[i]...)
	}
	return
}

func TestScanlineRoundTrip(t *testing.T) {
	ctx := context.Background()
	reg := &metadata.Registry{}
	if err := reg.Register(openexr.Adapter{}); err != nil {
		t.Fatal(err)
	}
	opaque := attr("vendor", "vendorType", []byte{1, 0, 0xff})
	h := append(baseHeader(1, 2, 0), opaque...)
	h = append(h, attr("comments", "string", []byte("old"))...)
	src, table, pixels := exrFile(0, h, [][]byte{
		append(words(0, 2), 0, 0x3c), append(words(1, 2), 0, 0x40),
	}, []int{1, 0}) // Logical table order differs from file order.
	m, err := reg.Read(ctx, "openexr", bytes.NewReader(src[:table]))
	if err != nil {
		t.Fatal(err)
	}
	if m.Width != 1 || m.Height != 2 || m.Variant != "scanlineimage" || !reflect.DeepEqual(m.Fields[metadata.Comments], []string{"old"}) {
		t.Fatalf("read = %+v", m)
	}
	patch := metadata.Patch{
		{Op: metadata.Set, Field: metadata.Comments, Values: []string{"Grüße\n"}},
		{Op: metadata.Set, Field: openexr.Owner, Values: []string{""}},
	}
	var out bytes.Buffer
	if err := reg.Update(ctx, "openexr", bytes.NewReader(src), &out, patch); err != nil {
		t.Fatal(err)
	}
	delta := out.Len() - len(src)
	if delta <= 0 || !bytes.Equal(out.Bytes()[pixels+delta:], src[pixels:]) {
		t.Fatal("pixel chunks changed")
	}
	for i := range 2 {
		if got, want := le.Uint64(out.Bytes()[table+delta+8*i:]), le.Uint64(src[table+8*i:])+uint64(delta); got != want {
			t.Fatalf("offset %d = %d, want %d", i, got, want)
		}
	}
	m, err = reg.Read(ctx, "openexr", bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(m.Fields, metadata.Fields{metadata.Comments: {"Grüße\n"}, openexr.Owner: {""}}) {
		t.Fatalf("fields = %v", m.Fields)
	}
	if got := m.Native[8]; got.Name != "vendor" || got.Standard != "OpenEXR" || !bytes.Equal(got.Data, opaque) {
		t.Fatalf("native attribute = %+v", got)
	}
	var smaller bytes.Buffer
	if err := reg.Update(ctx, "openexr", bytes.NewReader(out.Bytes()), &smaller, metadata.Patch{
		{Op: metadata.Remove, Field: metadata.Comments}, {Op: metadata.Remove, Field: openexr.Owner},
	}); err != nil {
		t.Fatal(err)
	}
	want, _, _ := exrFile(0, append(baseHeader(1, 2, 0), opaque...), [][]byte{
		append(words(0, 2), 0, 0x3c), append(words(1, 2), 0, 0x40),
	}, []int{1, 0})
	if !bytes.Equal(smaller.Bytes(), want) {
		t.Fatal("removal changed unrelated bytes or failed to shrink chunk offsets")
	}
}

func TestMultipartEditMovesEveryOffset(t *testing.T) {
	ctx := context.Background()
	first := append(baseHeader(1, 1, 0), attr("comments", "string", []byte("first part"))...)
	second := append(baseHeader(1, 1, 0), attr("comments", "string", []byte("second part"))...)
	for i, h := range [][]byte{first, second} {
		h = append(h, attr("name", "string", []byte{byte('a' + i)})...)
		partType := "scanlineimage"
		if i == 1 {
			partType = "deepscanline"
			h = append(h, attr("version", "int", words(1))...)
		}
		h = append(h, attr("type", "string", []byte(partType))...)
		h = append(h, attr("chunkCount", "int", words(1))...)
		if i == 0 {
			first = h
		} else {
			second = h
		}
	}
	header := append(append(bytes.Clone(first), 0), second...)
	header = append(header, 0)
	deepChunk := words(1, 0, 4, 0, 2, 0, 2, 0, 1)
	deepChunk = append(deepChunk, 0, 0x3c)
	src, table, pixels := exrFile(0x1800, header, [][]byte{append(words(0, 0, 2), 0, 0x3c), deepChunk}, []int{1, 0})

	var out bytes.Buffer
	a := openexr.Adapter{Part: 1}
	err := a.Rewrite(ctx, bytes.NewReader(src), &out, metadata.Patch{
		{Op: metadata.Set, Field: metadata.Comments, Values: []string{"edited deep part"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	delta := len("edited deep part") - len("second part")
	if !bytes.Equal(out.Bytes()[8:8+len(first)], first) || !bytes.Equal(out.Bytes()[pixels+delta:], src[pixels:]) {
		t.Fatal("first part header or pixel chunks changed")
	}
	for i := range 2 {
		if got, want := le.Uint64(out.Bytes()[table+delta+8*i:]), le.Uint64(src[table+8*i:])+uint64(delta); got != want {
			t.Fatalf("offset %d = %d, want %d", i, got, want)
		}
	}
	m, err := a.Read(ctx, bytes.NewReader(out.Bytes()))
	if err != nil || m.PageIndex == nil || *m.PageIndex != 1 || m.PageCount != 2 ||
		m.Variant != "deepscanline" || !reflect.DeepEqual(m.Fields[metadata.Comments], []string{"edited deep part"}) {
		t.Fatalf("read = %+v, %v", m, err)
	}
}

func TestTiledRipmapRoundUp(t *testing.T) {
	h := append(baseHeader(3, 2, 0), attr("tiles", "tiledesc", append(words(2, 2), 0x12))...)
	// X levels have 2 + 1 + 1 tiles, Y levels have 1 + 1.
	var chunks [][]byte
	for ly := range uint32(2) {
		for lx := range uint32(3) {
			xCount := uint32(1)
			if lx == 0 {
				xCount = 2
			}
			for x := range xCount {
				levelW := [...]uint32{3, 2, 1}[lx]
				levelH := [...]uint32{2, 1}[ly]
				packed := 2 * min(2, levelW-2*x) * levelH
				chunks = append(chunks, append(words(x, 0, lx, ly, packed), make([]byte, packed)...))
			}
		}
	}
	src, table, pixels := exrFile(0x200, h, chunks, []int{6, 1, 2, 3, 4, 5, 0, 7})
	var out bytes.Buffer
	a := openexr.Adapter{}
	if err := a.Rewrite(context.Background(), bytes.NewReader(src), &out, metadata.Patch{
		{Op: metadata.Set, Field: openexr.Owner, Values: []string{"A"}},
	}); err != nil {
		t.Fatal(err)
	}
	if delta := out.Len() - len(src); delta != 18 || !bytes.Equal(out.Bytes()[pixels+delta:], src[pixels:]) {
		t.Fatalf("owner attribute length = %d, or image chunks changed", delta)
	}
	stale := bytes.Clone(src)
	first, second := le.Uint64(stale[table:]), le.Uint64(stale[table+8:])
	le.PutUint64(stale[table:], second)
	le.PutUint64(stale[table+8:], first)
	out.Reset()
	if err := a.Rewrite(context.Background(), bytes.NewReader(stale), &out, nil); err == nil || out.Len() != 0 {
		t.Fatalf("swapped tile offsets accepted: error=%v, wrote %d bytes", err, out.Len())
	}
}

func TestUnnamedSinglePartDeepTile(t *testing.T) {
	h := append(baseHeader(1, 1, 0), attr("tiles", "tiledesc", append(words(1, 1), 0))...)
	h = append(h, attr("type", "string", []byte("deeptile"))...)
	h = append(h, attr("version", "int", words(1))...)
	h = append(h, attr("chunkCount", "int", words(1))...)
	chunk := append(words(0, 0, 0, 0, 4, 0, 2, 0, 2, 0, 1), 0, 0x3c)
	src, _, pixels := exrFile(0x800, h, [][]byte{chunk}, []int{0})
	var out bytes.Buffer
	if err := (openexr.Adapter{}).Rewrite(context.Background(), bytes.NewReader(src), &out, metadata.Patch{
		{Op: metadata.Set, Field: metadata.Comments, Values: []string{"deep tile"}},
	}); err != nil {
		t.Fatal(err)
	}
	if delta := out.Len() - len(src); delta != 29 || !bytes.Equal(out.Bytes()[pixels+delta:], chunk) {
		t.Fatal("deep tile changed")
	}
	for _, field := range []int{16, 24, 32} {
		bad := bytes.Clone(src)
		le.PutUint64(bad[pixels+field:], 0)
		out.Reset()
		if err := (openexr.Adapter{}).Rewrite(context.Background(), bytes.NewReader(bad), &out, nil); err == nil || out.Len() != 0 {
			t.Fatalf("zero size at deep chunk field %d accepted: error=%v, wrote %d bytes", field, err, out.Len())
		}
	}
}

func TestReadLeavesOffsetTableUnread(t *testing.T) {
	h := baseHeader(1, 1, 0)
	src, table, _ := exrFile(0, h, [][]byte{append(words(0, 2), 0, 0x3c)}, []int{0})
	r := bytes.NewReader(src)
	if _, err := (openexr.Adapter{}).Read(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if r.Len() != len(src)-table {
		t.Fatalf("metadata read consumed %d bytes, want %d", len(src)-r.Len(), table)
	}
}

func TestRewriteRejectsInvalidLayoutBeforeWriting(t *testing.T) {
	h := baseHeader(1, 2, 0)
	src, table, pixels := exrFile(0, h, [][]byte{
		append(words(0, 2), 0, 0x3c), append(words(1, 2), 0, 0x40),
	}, []int{0, 1})
	for _, tc := range []struct {
		name string
		edit func([]byte) []byte
	}{
		{"zero offset", func(b []byte) []byte { le.PutUint64(b[table:], 0); return b }},
		{"overlap", func(b []byte) []byte { le.PutUint32(b[pixels+4:], 3); return b }},
		{"duplicate offset", func(b []byte) []byte { le.PutUint64(b[table+8:], uint64(pixels)); return b }},
		{"truncated chunk", func(b []byte) []byte { return b[:len(b)-1] }},
		{"truncated table", func(b []byte) []byte { return b[:table+12] }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := (openexr.Adapter{}).Rewrite(context.Background(), bytes.NewReader(tc.edit(bytes.Clone(src))), &out, metadata.Patch{
				{Op: metadata.Set, Field: metadata.Comments, Values: []string{"edited"}},
			})
			if err == nil || out.Len() != 0 {
				t.Fatalf("error=%v, wrote %d bytes", err, out.Len())
			}
		})
	}
}

func TestNativeTextAndNoOp(t *testing.T) {
	ctx := context.Background()
	h := append(baseHeader(1, 1, 0), attr("comments", "string", []byte{0xff})...)
	src, _, _ := exrFile(0, h, [][]byte{append(words(0, 2), 0, 0x3c)}, []int{0})
	a := openexr.Adapter{}
	m, err := a.Read(ctx, bytes.NewReader(src))
	if err != nil || len(m.Fields[metadata.Comments]) != 0 || len(m.Warnings) != 1 {
		t.Fatalf("read = %+v, %v", m, err)
	}
	var out bytes.Buffer
	if err := a.Rewrite(ctx, bytes.NewReader(src), &out, metadata.Patch{
		{Op: metadata.Remove, Field: openexr.Owner},
	}); err != nil || !bytes.Equal(src, out.Bytes()) {
		t.Fatalf("no-op changed input: %v", err)
	}
	out.Reset()
	if err := a.Rewrite(ctx, bytes.NewReader(src), &out, metadata.Patch{
		{Op: metadata.Set, Field: metadata.Comments, Values: []string{"contains\x00NUL"}},
	}); !errors.Is(err, metadata.ErrInvalidPatch) || out.Len() != 0 {
		t.Fatalf("NUL patch error = %v, output bytes = %d", err, out.Len())
	}
}

func TestReferenceScanlineFixtures(t *testing.T) {
	files, err := os.ReadDir("../../testimgs/openexr")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".exr") {
			continue
		}
		t.Run(f.Name(), func(t *testing.T) {
			src, err := os.ReadFile("../../testimgs/openexr/" + f.Name())
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			a := openexr.Adapter{}
			var changed, restored bytes.Buffer
			if err := a.Rewrite(ctx, bytes.NewReader(src), &changed, metadata.Patch{
				{Op: metadata.Set, Field: metadata.Comments, Values: []string{"test"}},
			}); err != nil {
				t.Fatal(err)
			}
			if err := a.Rewrite(ctx, &changed, &restored, metadata.Patch{
				{Op: metadata.Remove, Field: metadata.Comments},
			}); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(src, restored.Bytes()) {
				t.Fatal("round trip did not restore the reference file")
			}
		})
	}
}

func FuzzReadAndRewrite(f *testing.F) {
	src, _, _ := exrFile(0, baseHeader(1, 1, 0), [][]byte{append(words(0, 2), 0, 0x3c)}, []int{0})
	f.Add(src)
	f.Add(src[:12])
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		a := openexr.Adapter{}
		ctx := context.Background()
		_, _ = a.Read(ctx, bytes.NewReader(data))
		var out bytes.Buffer
		err := a.Rewrite(ctx, bytes.NewReader(data), &out, metadata.Patch{
			{Op: metadata.Set, Field: metadata.Comments, Values: []string{"fuzz"}},
		})
		if err != nil {
			if out.Len() != 0 {
				t.Fatal("invalid input produced output")
			}
			return
		}
		m, err := a.Read(ctx, &out)
		if err != nil || !reflect.DeepEqual(m.Fields[metadata.Comments], []string{"fuzz"}) {
			t.Fatalf("rewritten metadata = %+v, %v", m, err)
		}
	})
}

func TestPrivacyHeader(t *testing.T) {
	h := append(baseHeader(1, 1, 0), attr("owner", "string", []byte("private"))...)
	h = append(h, attr("longitude", "float", words(123))...)
	src, _, pixels := exrFile(0, h, [][]byte{append(words(0, 2), 0, 0x3c)}, []int{0})
	var out bytes.Buffer
	if err := (openexr.Adapter{}).Sanitize(t.Context(), bytes.NewReader(src), &out, metadata.RemovePersonalData); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out.Bytes(), []byte("private")) || bytes.Contains(out.Bytes(), []byte("longitude")) || !bytes.HasSuffix(out.Bytes(), src[pixels:]) {
		t.Fatal("EXR privacy")
	}
	if err := (openexr.Adapter{}).Rewrite(t.Context(), &out, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
}

func TestOpenEXRPhysicalDimensions(t *testing.T) {
	h := bytes.Replace(baseHeader(1, 1, 0), attr("pixelAspectRatio", "float", words(0x3f800000)), attr("pixelAspectRatio", "float", words(0x3fc00000)), 1)
	h = append(h, attr("xDensity", "float", words(0x42c80000))...)
	src, _, _ := exrFile(0, h, nil, nil)
	m, err := (openexr.Adapter{}).Read(t.Context(), bytes.NewReader(src))
	if err != nil || m.Technical.DPI == nil || m.Technical.DPI.X != 100 || m.Technical.DPI.Y != 150 || m.Technical.PixelAspectRatio == nil || *m.Technical.PixelAspectRatio != 1.5 {
		t.Fatal(m, err)
	}
}

func TestColorCoordinates(t *testing.T) {
	header := append(baseHeader(1, 1, 0), attr("chromaticities", "chromaticities", words(0x3f000000, 0, 0, 0, 0, 0, 0, 0x3e800000))...)
	data, _, _ := exrFile(0, header, nil, nil)
	m, err := (openexr.Adapter{}).Read(t.Context(), bytes.NewReader(data))
	if err != nil || m.Color == nil || m.Color.Chromaticities.Red.X != .5 || m.Color.WhitePoint.Y != .25 {
		t.Fatal(m, err)
	}
}

func TestSampleTypes(t *testing.T) {
	for code, want := range []metadata.SampleType{metadata.SampleInteger, metadata.SampleHalfFloat, metadata.SampleFloat} {
		header := baseHeader(1, 1, 0)
		start := bytes.Index(header, []byte("Y\x00")) + 2
		le.PutUint32(header[start:], uint32(code))
		header = append(header, attr("whiteLuminance", "float", words(0x42c80000))...)
		header = append(header, attr("toneMapping", "string", []byte("Filmic"))...)
		data, _, _ := exrFile(0, header, nil, nil)
		m, err := (openexr.Adapter{}).Read(t.Context(), bytes.NewReader(data))
		if err != nil || m.HDR == nil || m.HDR.SampleType != want || m.HDR.WhiteLuminance == nil || *m.HDR.WhiteLuminance != 100 || m.HDR.ToneMapping != "Filmic" {
			t.Fatal(m, err)
		}
	}
}
