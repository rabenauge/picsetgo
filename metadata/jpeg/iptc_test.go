package jpeg

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"errors"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func fixtureResource(id uint16, data []byte) []byte {
	r := append([]byte("8BIM"), byte(id>>8), byte(id), 2, 'a', 'b', 0xfe)
	r = binary.BigEndian.AppendUint32(r, uint32(len(data)))
	r = append(r, data...)
	if len(data)%2 == 1 {
		r = append(r, 0xff)
	}
	return r
}

func TestIPTCEditKeepsOtherResourcesAndDatasets(t *testing.T) {
	other := fixtureResource(0x040f, []byte{10, 20, 30})
	privateResource := fixtureResource(iimResource, []byte{23, 24})
	copy(privateResource, "MeSa")
	header := bytes.Join([][]byte{[]byte("Photoshop 3.0\x00"), other, privateResource}, nil)
	// Extended length encoding and private data must remain exactly as supplied.
	private := []byte{0x1c, 2, 220, 0x80, 1, 2, 0, 42}
	iim := append([]byte{0x1c, 2, 25, 0, 3, 'o', 'n', 'e'}, private...)
	in := append(slices.Clone(header), fixtureResource(0x0404, iim)...)
	oldDigest := md5.Sum(iim)
	in = append(in, fixtureResource(0x0425, oldDigest[:])...)
	out, err := rewriteIPTC(in, metadata.Patch{{Op: metadata.Add, Field: metadata.Keywords, Values: []string{"café", "two"}}, {Op: metadata.Set, Field: metadata.Title, Values: []string{"new"}}})
	if err != nil {
		t.Fatal(err)
	}
	fields, err := parseIPTC(out)
	if err != nil || !slices.Equal(fields[metadata.Keywords], []string{"one", "café", "two"}) || !slices.Equal(fields[metadata.Title], []string{"new"}) {
		t.Fatal(fields, err)
	}
	if !bytes.HasPrefix(out, header) || !bytes.Contains(out, private) || !bytes.Contains(out, []byte{0x1c, 1, 90, 0, 3, 27, '%', 'G'}) {
		t.Fatal("changed private data or missed UTF-8 declaration")
	}
	dataLen := binary.BigEndian.Uint32(out[len(header)+10:])
	raw := out[len(header)+14 : len(header)+14+int(dataLen)]
	hash := md5.Sum(raw)
	if !bytes.Equal(out[len(out)-16:], hash[:]) {
		t.Fatal("stale IPTC digest")
	}
	in[len(in)-1] ^= 0xff
	if _, err := rewriteIPTC(in, metadata.Patch{{Op: metadata.Remove, Field: metadata.Keywords}}); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatal("rewrote a pre-existing IPTC digest conflict", err)
	}
}

func TestIPTCUnsafeAndMalformed(t *testing.T) {
	mk := func(b []byte) []byte { return append([]byte("Photoshop 3.0\x00"), fixtureResource(0x0404, b)...) }
	p := metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"new"}}}
	for _, input := range [][]byte{mk([]byte{0x1c, 2, 25, 0, 1}), mk([]byte{0x1c, 2, 25, 0x80, 5, 0, 0, 0, 0, 0}), mk([]byte{0x1c, 2, 25, 0x80, 0})} {
		if _, err := rewriteIPTC(input, p); err == nil {
			t.Fatalf("accepted malformed packet %x", input)
		}
	}
	input := mk([]byte{0x1c, 1, 90, 0, 3, 27, '-', 'A', 0x1c, 2, 5, 0, 1, 0xe9})
	if _, err := rewriteIPTC(input, p); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatal(err)
	}
}

func TestIPTCAppendKeepsExistingDatasetHeaders(t *testing.T) {
	one := []byte{0x1c, 2, 25, 0x80, 2, 0, 3, 'o', 'n', 'e'}
	private := []byte{0x1c, 2, 240, 0, 1, 'p'}
	two := []byte{0x1c, 2, 25, 0, 3, 't', 'w', 'o'}
	orig := bytes.Join([][]byte{one, private, two}, nil)
	out, err := editIIM(orig, metadata.Patch{{Op: metadata.Add, Field: metadata.Keywords, Values: []string{"three"}}})
	if err != nil || !bytes.HasPrefix(out, orig) {
		t.Fatalf("rewrote existing datasets on append: %x, %v", out, err)
	}
}

func TestJPEGSyncsEXIFIPTCAndXMP(t *testing.T) {
	orig := sourceJPEG(t)
	before := metadata.Patch{{Op: metadata.Set, Field: metadata.Authors, Values: []string{"old author"}}}
	exif, err := rewriteEXIF(nil, before)
	if err != nil {
		t.Fatal(err)
	}
	iptc, err := rewriteIPTC(nil, before)
	if err != nil {
		t.Fatal(err)
	}
	xmp, err := rewriteXMP(nil, metadata.Patch{{Op: metadata.Set, Field: metadata.Authors, Values: []string{"XMP author"}}})
	if err != nil {
		t.Fatal(err)
	}
	data := withSegments(orig, segmentBytes(0xe1, exif), segmentBytes(0xed, iptc), segmentBytes(0xe1, append([]byte(xmpHeader), xmp...)))
	initial, err := (Adapter{}).Read(t.Context(), bytes.NewReader(data))
	if err != nil || !slices.Equal(initial.Fields[metadata.Authors], []string{"XMP author"}) || len(initial.Warnings) == 0 {
		t.Fatal(initial, err)
	}
	origins := initial.SourcesFor(metadata.Authors)
	if len(origins) != 3 || !slices.Equal(initial.Conflicts, []metadata.Field{metadata.Authors}) {
		t.Fatal(origins, initial.Conflicts)
	}
	for i, standard := range []string{"XMP", "IPTC", "EXIF"} {
		s := origins[i]
		want := []string{"XMP author", "old author", "old author"}[i]
		if s.Standard != standard || s.Selected != (i == 0) || !slices.Equal(s.Values, []string{want}) ||
			s.NativeIndex == nil || initial.Native[*s.NativeIndex].Standard != standard {
			t.Fatal(s)
		}
	}
	origins[0].Values[0] = "changed"
	*origins[0].NativeIndex = -1
	if s := initial.WithDetails().SourcesFor(metadata.Authors); len(s) != 3 || *s[0].NativeIndex < 0 ||
		s[0].Values[0] != "XMP author" || initial.Fields[metadata.Authors][0] != "XMP author" {
		t.Fatal("sources share state or depend on projection count", s)
	}
	var output bytes.Buffer
	patch := metadata.Patch{{Op: metadata.Set, Field: metadata.Authors, Values: []string{"new author"}}}
	err = (Adapter{}).Rewrite(t.Context(), bytes.NewReader(data), &output, patch)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := (Adapter{}).Read(t.Context(), bytes.NewReader(output.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Conflicts) != 0 || len(doc.SourcesFor(metadata.Authors)) != 3 {
		t.Fatal("synchronized values", doc.FieldSources, doc.Conflicts)
	}
	for _, std := range []string{"EXIF", "IPTC", "XMP"} {
		block := slices.IndexFunc(doc.Native, func(b metadata.NativeBlock) bool { return b.Standard == std })
		if block < 0 {
			t.Fatal("missing", std)
		}
		b := doc.Native[block].Data
		read := parseEXIF
		switch std {
		case "IPTC":
			read = parseIPTC
		case "XMP":
			read = parseXMP
			b = b[len(xmpHeader):]
		}
		got, err := read(b)
		if err != nil || !slices.Equal(got[metadata.Authors], patch[0].Values) {
			t.Fatalf("%s authors: %v, %v", std, got, err)
		}
	}
	scan := bytes.Index(orig, []byte{0xff, 0xda})
	if !bytes.HasSuffix(output.Bytes(), orig[scan:]) {
		t.Fatal("JPEG scan bytes changed")
	}
	output.Reset()
	patch[0].Values = []string{"Renée"}
	if err := (Adapter{}).Rewrite(t.Context(), bytes.NewReader(data), &output, patch); !errors.Is(err, metadata.ErrUnsupported) || output.Len() != 0 {
		t.Fatalf("unrepresentable EXIF artist partially changed the JPEG: %v, %d", err, output.Len())
	}
}

func TestCompleteIPTCCreationTime(t *testing.T) {
	var first, next bytes.Buffer
	date := metadata.Patch{{Field: metadata.DateCreated, Op: metadata.Set, Values: []string{"2026-03-04"}}}
	clock := metadata.Patch{{Field: metadata.TimeCreated, Op: metadata.Set, Values: []string{"12:00:00+01:00"}}}
	if err := (Adapter{NewFieldStandard: "IPTC"}).Rewrite(t.Context(), bytes.NewReader(sourceJPEG(t)), &first, date); err != nil {
		t.Fatal(err)
	}
	if err := (Adapter{}).Rewrite(t.Context(), &first, &next, clock); err != nil {
		t.Fatal(err)
	}
	m, err := (Adapter{}).Read(t.Context(), &next)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Native) != 1 || m.Native[0].Standard != "IPTC" || !slices.Equal(m.Fields[metadata.TimeCreated], clock[0].Values) {
		t.Fatalf("expected a single IIM packet, got %v, %v", m.FieldSources, err)
	}
}
