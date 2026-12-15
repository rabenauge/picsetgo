package heif

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	avifcodec "github.com/rabenauge/picsetgo/formats/avif"
	"github.com/rabenauge/picsetgo/metadata"
)

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "internal", "heif", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func rewrite(t *testing.T, a Adapter, data []byte, patch metadata.Patch) []byte {
	t.Helper()
	var dst bytes.Buffer
	if err := a.Rewrite(context.Background(), bytes.NewReader(data), &dst, patch); err != nil {
		t.Fatal(err)
	}
	return dst.Bytes()
}

func read(t *testing.T, a Adapter, data []byte) *metadata.Metadata {
	t.Helper()
	m, err := a.Read(context.Background(), bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestRewriteStill(t *testing.T) {
	for _, tc := range []struct {
		format, fixture string
		decode          func(io.Reader) (image.Image, error)
	}{
		{"avif", "premultiplied.avif", avifcodec.Decode},
		{"avif", "rotated.avif", avifcodec.Decode},
		{"heic", "rotated.heic", nil},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			ctx := context.Background()
			data := fixture(t, tc.fixture)
			a := Adapter{Format: tc.format}
			var registry metadata.Registry
			if err := registry.Register(a); err != nil {
				t.Fatal(err)
			}
			before := read(t, a, data)
			if before.Format != tc.format || before.Width == 0 || before.Height == 0 {
				t.Fatalf("unexpected primary item: %+v", before)
			}
			var dst bytes.Buffer
			patch := metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"Grüße"}}}
			if err := registry.Update(ctx, tc.format, bytes.NewReader(data), &dst, patch); err != nil {
				t.Fatal(err)
			}
			if m := read(t, a, dst.Bytes()); !reflect.DeepEqual(m.Fields[metadata.Title], []string{"Grüße"}) ||
				m.Width != before.Width || m.Height != before.Height || len(m.Native) != len(before.Native)+1 {
				t.Fatalf("unexpected round trip: %+v", m)
			}
			assertMediaData(t, data, dst.Bytes())
			if tc.decode != nil {
				originalImage, err := tc.decode(bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
				outputImage, err := tc.decode(bytes.NewReader(dst.Bytes()))
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(originalImage, outputImage) {
					t.Fatal("decoded pixels changed")
				}
			}
			after := rewrite(t, a, dst.Bytes(), metadata.Patch{{Op: metadata.Remove, Field: metadata.Title}})
			if m := read(t, a, after); len(m.Fields[metadata.Title]) != 0 {
				t.Fatalf("title survived removal: %+v", m.Fields)
			}
			if noChange := rewrite(t, a, after, nil); !bytes.Equal(noChange, after) {
				t.Fatal("empty patch changed the file")
			}
		})
	}
}

func TestEXIFAndXMP(t *testing.T) {
	a := Adapter{NewFieldStandard: "EXIF"}
	data := rewrite(t, a, fixture(t, "opaque.avif"), metadata.Patch{
		{Op: metadata.Set, Field: metadata.Description, Values: []string{"Original"}},
	})
	m := read(t, a, data)
	if s := m.SourcesFor(metadata.Description); len(s) != 1 || s[0].Standard != "EXIF" || s[0].Source == "" || !s[0].Selected {
		t.Fatal(s)
	}
	if len(m.Native) != 1 || m.Native[0].Standard != "EXIF" || !bytes.Equal(m.Native[0].Data[:4], make([]byte, 4)) {
		t.Fatalf("unexpected EXIF item: %+v", m.Native)
	}
	data = rewrite(t, Adapter{}, data, metadata.Patch{
		{Op: metadata.Set, Field: metadata.Description, Values: []string{"Edited"}},
		{Op: metadata.Set, Field: metadata.Keywords, Values: []string{"a"}},
		{Op: metadata.Add, Field: metadata.Keywords, Values: []string{"b"}},
	})
	m = read(t, a, data)
	want := metadata.Fields{metadata.Description: {"Edited"}, metadata.Keywords: {"a", "b"}}
	if len(m.Native) != 2 || !reflect.DeepEqual(m.Fields, want) {
		t.Fatalf("read %+v, want %v", m, want)
	}
}

func TestWrongBrandAndTruncatedInput(t *testing.T) {
	ctx := context.Background()
	data := fixture(t, "opaque.avif")
	if _, err := (Adapter{Format: "heic"}).Read(ctx, bytes.NewReader(data)); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatalf("wrong brand: %v", err)
	}
	var dst bytes.Buffer
	err := (Adapter{}).Rewrite(ctx, bytes.NewReader(data[:len(data)-1]), &dst, metadata.Patch{
		{Op: metadata.Set, Field: metadata.Title, Values: []string{"Title"}},
	})
	if err == nil || dst.Len() != 0 {
		t.Fatalf("truncated file: %v, %d output bytes", err, dst.Len())
	}
}

func assertMediaData(t *testing.T, before, after []byte) {
	t.Helper()
	ctx := context.Background()
	original, err := boxes(ctx, before)
	if err != nil {
		t.Fatal(err)
	}
	output, err := boxes(ctx, after)
	if err != nil {
		t.Fatal(err)
	}
	for i, b := range original {
		if b.kind == "mdat" && (output[i].kind != "mdat" ||
			output[i].start != b.start || !bytes.Equal(output[i].payload, b.payload)) {
			t.Fatalf("original mdat %d moved or changed", i)
		}
	}
}

// Assemble a generic HEIF with 32-bit item IDs and a two-extent XMP item.
// With shared set, the same packet describes two images via separate cdsc boxes.
func itemDataFile(shared bool) []byte {
	const primary = 70000
	const xmp = 70001
	const secondary = 70002
	full := func(kind string, version byte, payload []byte) []byte {
		return encodeBox(kind, append([]byte{version, 0, 0, 0}, payload...))
	}
	entry := func(id uint32, itemType string) []byte {
		fields := append(be.AppendUint32(nil, id), 0, 0)
		return full("infe", 3, append(fields, itemType...))
	}
	reference := func(to uint32) []byte {
		fields := be.AppendUint32(nil, xmp)
		fields = be.AppendUint16(fields, 1)
		return encodeBox("cdsc", be.AppendUint32(fields, to))
	}
	const xml = `<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns:dc="http://purl.org/dc/elements/1.1/"><rdf:Description dc:title="First"/></rdf:RDF>`
	const split = 35
	idat := append([]byte("abcd"), xml[:split]...)
	idat = append(idat, "gap"...)
	idat = append(idat, xml[split:]...)
	info := be.AppendUint32(nil, 3)
	info = append(info, entry(primary, "av01primary\x00")...)
	info = append(info, entry(xmp, "mimeXMP\x00"+xmpMIME+"\x00")...)
	info = append(info, entry(secondary, "av01secondary\x00")...)
	info = append(info, encodeBox("free", nil)...)
	loc := append([]byte{0x44, 0}, be.AppendUint32(nil, 3)...)
	for _, id := range []uint32{primary, xmp, secondary} {
		loc = be.AppendUint32(loc, id)
		loc = append(loc, 0, 1, 0, 0) // idat construction, local data reference.
		if id == xmp {
			loc = be.AppendUint16(loc, 2)
			for _, value := range []uint32{4, split, 4 + split + 3, uint32(len(xml)) - split} {
				loc = be.AppendUint32(loc, value)
			}
		} else {
			loc = be.AppendUint16(loc, 1)
			loc = be.AppendUint32(loc, 0)
			loc = be.AppendUint32(loc, 4)
		}
	}
	var refs []byte
	if shared {
		refs = append(refs, reference(secondary)...)
	}
	refs = append(refs, reference(primary)...)
	h := append([]byte{0, 0, 0, 0}, "pict"...)
	h = append(h, make([]byte, 13)...)
	meta := full("hdlr", 0, h)
	meta = append(meta, full("pitm", 1, be.AppendUint32(nil, primary))...)
	meta = append(meta, full("iinf", 1, info)...)
	meta = append(meta, full("iloc", 2, loc)...)
	meta = append(meta, full("iref", 1, refs)...)
	ispe := full("ispe", 0, be.AppendUint32(be.AppendUint32(nil, 42), 17))
	ipco := encodeBox("ipco", append(ispe, encodeBox("colr", []byte("proftest ICC data"))...))
	ipma := be.AppendUint32(be.AppendUint32(nil, 1), primary)
	ipma = full("ipma", 1, append(ipma, 2, 0x81, 2))
	meta = append(meta, encodeBox("iprp", append(ipco, ipma...))...)
	group := be.AppendUint32(be.AppendUint32(nil, 1), 2)
	group = be.AppendUint32(be.AppendUint32(group, primary), secondary)
	meta = append(meta, encodeBox("grpl", full("altr", 0, group))...)
	meta = append(meta, encodeBox("idat", idat)...)
	file := append(encodeBox("ftyp", []byte("mif1\x00\x00\x00\x00mif1")), full("meta", 0, meta)...)
	be.PutUint32(file[len(file)-len(meta)-12:], 0) // The top-level meta extends to EOF.
	return file
}

func TestGenericHEIFItemData(t *testing.T) {
	ctx := context.Background()
	a := Adapter{Format: "heif", NewFieldStandard: "EXIF"}
	input := itemDataFile(false)
	original := read(t, a, input)
	if !reflect.DeepEqual(original.Fields[metadata.Title], []string{"First"}) ||
		original.Width != 42 || original.Height != 17 || len(original.Native) != 2 ||
		original.Native[0].Standard != "ICC" || string(original.Native[0].Data) != "test ICC data" {
		t.Fatalf("unexpected primary item: %+v", original)
	}
	output := rewrite(t, a, input, metadata.Patch{
		{Op: metadata.Set, Field: metadata.Title, Values: []string{"Second"}},
		{Op: metadata.Set, Field: metadata.Description, Values: []string{"New EXIF item"}},
	})
	m := read(t, a, output)
	want := metadata.Fields{metadata.Title: {"Second"}, metadata.Description: {"New EXIF item"}}
	if !reflect.DeepEqual(m.Fields, want) || len(m.Native) != 3 ||
		!reflect.DeepEqual(m.Native[0], original.Native[0]) || m.Native[2].Source != "item 2" {
		t.Fatalf("unexpected multi-extent edit: %+v", m)
	}
	before, err := parseContainer(ctx, "heif", input)
	if err != nil {
		t.Fatal(err)
	}
	after, err := parseContainer(ctx, "heif", output)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before.idat, after.idat) || after.tables["iloc"].payload[5] != 0 {
		t.Fatal("original idat or base offset width changed")
	}

	var dst bytes.Buffer
	err = a.Rewrite(ctx, bytes.NewReader(itemDataFile(true)), &dst, metadata.Patch{
		{Op: metadata.Remove, Field: metadata.Title},
	})
	if !errors.Is(err, metadata.ErrUnsupported) || dst.Len() != 0 {
		t.Fatalf("shared item rewrite: %v, %d output bytes", err, dst.Len())
	}
}

func TestRewriteRejectsIndexedOrOverLimit(t *testing.T) {
	a := Adapter{}
	data := fixture(t, "opaque.avif")
	patch := metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"Title"}}}
	for _, tc := range []struct {
		name  string
		extra []byte
	}{
		{"indexed", encodeBox("fidx", []byte{0, 0, 0, 0})},
		{"box limit", bytes.Repeat(encodeBox("free", nil), maxBoxes-4)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var dst bytes.Buffer
			err := a.Rewrite(context.Background(), bytes.NewReader(append(bytes.Clone(data), tc.extra...)), &dst, patch)
			if !errors.Is(err, metadata.ErrUnsupported) || dst.Len() != 0 {
				t.Fatalf("unsupported rewrite: %v, %d output bytes", err, dst.Len())
			}
		})
	}
}

func FuzzReadAndRewrite(f *testing.F) {
	f.Add("avif", fixture(f, "opaque.avif"))
	f.Add("heic", fixture(f, "rotated.heic"))
	f.Add("heif", itemDataFile(false))
	ctx := context.Background()
	patch := metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"Updated"}}}
	f.Fuzz(func(t *testing.T, format string, data []byte) {
		if len(data) > 1<<20 {
			t.Skip()
		}
		a := Adapter{Format: format}
		if _, err := a.Read(ctx, bytes.NewReader(data)); err != nil {
			return
		}
		var dst bytes.Buffer
		if err := a.Rewrite(ctx, bytes.NewReader(data), &dst, patch); err != nil {
			if dst.Len() != 0 {
				t.Fatalf("rewrite produced output before returning %v", err)
			}
			return
		}
		if m := read(t, a, dst.Bytes()); !reflect.DeepEqual(m.Fields[metadata.Title], []string{"Updated"}) {
			t.Fatalf("rewrite failed to set title: %+v", m.Fields)
		}
	})
}

func TestPrivacyDiscardsObsoletePackets(t *testing.T) {
	for _, format := range []string{"avif", "heic"} {
		a := Adapter{Format: format}
		base := fixture(t, "rotated."+format)
		orig := rewrite(t, a, base, metadata.Patch{{Op: metadata.Set, Field: metadata.Authors, Values: []string{"private-original"}}})
		src := rewrite(t, a, orig, metadata.Patch{{Op: metadata.Set, Field: metadata.Authors, Values: []string{"private-revision"}}, {Op: metadata.Set, Field: metadata.Title, Values: []string{"Coast"}}})
		for _, p := range []metadata.Privacy{metadata.StripMetadata, metadata.RemovePersonalData} {
			var dst bytes.Buffer
			if err := a.Sanitize(t.Context(), bytes.NewReader(src), &dst, p); err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(dst.Bytes(), []byte("private-")) {
				t.Fatal("obsolete bytes survived")
			}
			got := read(t, a, dst.Bytes())
			if len(got.Fields[metadata.Authors]) > 0 || (len(got.Fields[metadata.Title]) == 1) != (p == metadata.RemovePersonalData) {
				t.Fatal(got.Fields)
			}
			if format == "avif" {
				before, err := avifcodec.Decode(bytes.NewReader(base))
				if err != nil {
					t.Fatal(err)
				}
				after, err := avifcodec.Decode(&dst)
				if err != nil || !reflect.DeepEqual(before, after) {
					t.Fatal("AVIF pixel change", err)
				}
			}
		}
	}
}

func TestTechnicalAlpha(t *testing.T) {
	for _, name := range []string{"premultiplied.avif", "alpha.avif", "opaque.avif"} {
		m := read(t, Adapter{}, fixture(t, name))
		tech := m.Technical
		if tech == nil || tech.HasAlpha == nil || *tech.HasAlpha != (name != "opaque.avif") || tech.Compression != "AV1" || (name == "premultiplied.avif" && tech.AlphaMode != "Premultiplied") {
			t.Fatal(name, tech)
		}
	}
}

func TestHDRProperties(t *testing.T) {
	var display []byte
	for _, v := range []uint16{13250, 34500, 7500, 3000, 34000, 16000, 15635, 16450} {
		display = be.AppendUint16(display, v)
	}
	display = be.AppendUint32(display, 10000000)
	display = be.AppendUint32(display, 50)
	properties := encodeBox("colr", append([]byte("nclx"), 0, 9, 0, 18, 0, 9, 128))
	properties = append(properties, encodeBox("clli", []byte{3, 232, 0, 200})...)
	properties = append(properties, encodeBox("mdcv", display)...)
	properties = append(properties, encodeBox("clli", []byte{0, 0, 0, 0})...)
	ipma := encodeBox("ipma", []byte{0, 0, 0, 0, 0, 0, 0, 2, 0, 1, 3, 1, 2, 3, 0, 2, 1, 4})
	payload := append(encodeBox("ipco", properties), ipma...)
	d := container{primary: 1, reserved: map[uint32]bool{}, tables: map[string]box{"iprp": {payload: payload, raw: encodeBox("iprp", payload)}}}
	m := &metadata.Metadata{Format: "avif"}
	if err := d.readProperties(t.Context(), m, maxMetadata); err != nil {
		t.Fatal(err)
	}
	h := m.WithDetails().HDR
	if h == nil || h.IsHDR == nil || !*h.IsHDR || h.MaxCLL == nil || *h.MaxCLL != 1000 || h.MaxFALL == nil || *h.MaxFALL != 200 || h.MasteringDisplay == nil || h.MasteringDisplay.Chromaticities.Red.X != .68 || m.Color.TransferFunction != "HLG" {
		t.Fatal(h)
	}
}
