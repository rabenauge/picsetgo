package tiff

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
)

func tagValue(tag, typ uint16, v string) entry {
	return entry{tag: tag, typ: typ, count: uint64(len(v)), data: []byte(v)}
}

const descriptiveXMP = `<r:RDF xmlns:r="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns:d="http://purl.org/dc/elements/1.1/" xmlns:u="urn:private"><r:Description d:description="XMP description"><u:private flag='y'/></r:Description></r:RDF>`

func TestPageMetadataFieldSources(t *testing.T) {
	d := directory{entries: []entry{
		tagValue(269, 2, "document\x00"), tagValue(285, 2, "page\x00"),
		tagValue(270, 2, "tag description\x00"), tagValue(33432, 2, "author\x00editor\x00"),
		tagValue(315, 129, "Zoë\x00"), tagValue(xmpTag, 1, descriptiveXMP),
		tagValue(34675, 7, "\x00profile"), tagValue(33723, 4, "\x00\xaa\xbb\xcc"),
		tagValue(34377, 1, "\x00resource"),
	}}
	m, err := readFields(t.Context(), d)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.native) != len(d.entries) || len(m.warnings) != 1 || !slices.Equal(m.fields[metadata.Description], []string{"XMP description"}) || !slices.Equal(m.fields[metadata.Copyright], []string{"author", "editor"}) || !slices.Equal(m.fields[metadata.Authors], []string{"Zoë"}) || m.fields[metadata.Title] != nil {
		t.Fatalf("read fields %v, native %v, warnings %v", m.fields, m.native, m.warnings)
	}
	doc := (&metadata.Metadata{Fields: m.fields, FieldSources: m.origins()}).WithDetails()
	if s := doc.SourcesFor(metadata.Description); len(s) != 2 || !s[0].Selected || s[1].Name != "ImageDescription" ||
		s[1].Values[0] != "tag description" || !slices.Equal(doc.Conflicts, []metadata.Field{metadata.Description}) {
		t.Fatal(s, doc.Conflicts)
	}
	for i, block := range m.native {
		if !bytes.Equal(block.Data, d.entries[i].data) {
			t.Fatalf("native block %d changed", i)
		}
	}

	changes := metadata.Patch{
		{Field: metadata.Description, Op: metadata.Set, Values: []string{"both"}},
		{Field: metadata.Authors, Op: metadata.Set, Values: []string{"李"}},
		{Field: metadata.Copyright, Op: metadata.Remove},
		{Field: metadata.Keywords, Op: metadata.Add, Values: []string{"one", "two"}},
	}
	edit, err := m.changes(t.Context(), changes, "XMP")
	if err != nil {
		t.Fatal(err)
	}
	if len(edit) != 4 || edit[270].typ != 2 || string(edit[270].data) != "both\x00" || edit[315].typ != 129 || string(edit[315].data) != "李\x00" {
		t.Fatalf("incorrect native edits: %v", edit)
	}
	if v, ok := edit[33432]; !ok || v != nil {
		t.Fatal("missing copyright deletion")
	}
	x := edit[xmpTag]
	if x.typ != 1 || x.count != uint64(len(x.data)) || !bytes.Contains(x.data, []byte(`<u:private flag='y'/>`)) {
		t.Fatal("lost native XML")
	}
	f, err := packet.ParseXMP(x.data, maxMetadata)
	if err != nil || !slices.Equal(f[metadata.Description], []string{"both"}) || !slices.Equal(f[metadata.Keywords], []string{"one", "two"}) {
		t.Fatalf("rewritten XMP: %v, %v", f, err)
	}
}

func TestPageMetadataCreationAndNoOp(t *testing.T) {
	m, err := readFields(t.Context(), directory{})
	if err != nil {
		t.Fatal(err)
	}
	set := metadata.Patch{{Field: metadata.Software, Op: metadata.Set, Values: []string{""}}}
	n, err := m.changes(t.Context(), set, "TIFF")
	if err != nil || len(n) != 1 || n[305].typ != 2 || !bytes.Equal(n[305].data, []byte{0}) {
		t.Fatalf("empty native field: %v %v", n, err)
	}
	for _, dest := range []string{"TIFF", "XMP"} {
		n, err = m.changes(t.Context(), append(set, metadata.Change{Field: metadata.Software, Op: metadata.Remove}), dest)
		if err != nil || len(n) != 0 {
			t.Fatalf("set then remove in %s: %v %v", dest, n, err)
		}
	}
	m, err = readFields(t.Context(), directory{entries: []entry{tagValue(270, 2, "XMP description\x00\x00"), tagValue(xmpTag, 1, descriptiveXMP)}})
	if err != nil {
		t.Fatal(err)
	}
	n, err = m.changes(t.Context(), metadata.Patch{{Field: metadata.Description, Op: metadata.Set, Values: []string{"XMP description"}}}, "XMP")
	if err != nil || len(n) != 0 {
		t.Fatalf("equal-value set rewrote attributes or ASCII padding: %v %v", n, err)
	}
}

func TestPageMetadataRejectsAmbiguousAndUnrepresentableEdits(t *testing.T) {
	for _, tc := range []struct {
		name    string
		entries []entry
		field   metadata.Field
		values  []string
	}{
		{"repeated tag", []entry{tagValue(305, 2, "first\x00"), tagValue(305, 2, "second\x00")}, metadata.Software, []string{"first"}},
		{"repeated packet", []entry{tagValue(xmpTag, 1, descriptiveXMP), tagValue(xmpTag, 1, descriptiveXMP)}, metadata.Title, []string{"title"}},
		{"opaque packet", []entry{tagValue(xmpTag, 1, "\xff\xfe<\x00")}, metadata.Software, []string{"tool"}},
		{"opaque native text", []entry{tagValue(315, 2, "Zoë\x00")}, metadata.Authors, []string{"new"}},
		{"opaque XMP type", []entry{tagValue(xmpTag, 7, descriptiveXMP)}, metadata.Title, []string{"title"}},
		{"ASCII", nil, metadata.Authors, []string{"Zoë"}},
		{"multivalue Artist", nil, metadata.Authors, []string{"first", "second"}},
		{"absent TIFF title", nil, metadata.Title, []string{"title"}},
		{"duplicate XMP property", []entry{tagValue(xmpTag, 1, strings.Replace(descriptiveXMP, "<u:private", "<d:description>second</d:description><u:private", 1))}, metadata.Description, []string{"XMP description"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := readFields(t.Context(), directory{entries: tc.entries})
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "repeated tag" {
				s := m.origins().For(metadata.Software)
				if len(s) != 2 || s[0].Values[0] != "first" || s[1].Values[0] != "second" {
					t.Fatal(s)
				}
			}
			if len(m.native) != len(tc.entries) {
				t.Fatal("missing native block")
			}
			if _, err := m.changes(t.Context(), metadata.Patch{{Field: tc.field, Op: metadata.Set, Values: tc.values}}, "TIFF"); !errors.Is(err, metadata.ErrUnsupported) {
				t.Fatalf("edit error = %v", err)
			}
		})
	}
}

func TestPageMetadataBudget(t *testing.T) {
	icc := entry{tag: 34675, typ: 7, count: maxMetadata, data: make([]byte, maxMetadata)}
	m, err := readFields(t.Context(), directory{entries: []entry{icc}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.changes(t.Context(), metadata.Patch{{Field: metadata.Software, Op: metadata.Set, Values: []string{""}}}, "TIFF"); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatalf("edit budget error = %v", err)
	}
	if _, err := readFields(t.Context(), directory{entries: []entry{icc, tagValue(305, 2, "\x00")}}); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatalf("read budget error = %v", err)
	}
}

func TestStructuralImageDescriptions(t *testing.T) {
	const omeNS = "http://www.openmicroscopy.org/Schemas/OME/2016-06"
	set := metadata.Patch{{Field: metadata.Description, Op: metadata.Set, Values: []string{"caption"}}}
	remove := metadata.Patch{{Field: metadata.Description, Op: metadata.Remove}}
	for _, raw := range []string{
		`<?xml version="1.0" encoding="UTF-8"?><!-- creator --><ome:OME xmlns:ome="` + omeNS + `"><ome:Image Name="µm"/></ome:OME>`,
		`<OME xmlns="http://www.openmicroscopy.org/XMLschemas/OME/FC/ome.xsd"/>`,
		"ImageJ=1.54f\r\nimages=4\r\nslices=4\r\n",
	} {
		d := directory{entries: []entry{tagValue(270, 2, raw+"\x00")}}
		m, err := readFields(t.Context(), d)
		if err != nil || m.fields[metadata.Description] != nil || len(m.native) != 1 || string(m.native[0].Data) != raw+"\x00" {
			t.Fatalf("read structural description as caption or lost native data: %+v %v", m, err)
		}
		n, err := m.changes(t.Context(), set, "XMP")
		if err != nil || len(n) != 1 || n[xmpTag] == nil {
			t.Fatalf("new caption destinations %v, %v", n, err)
		}
		if _, err := m.changes(t.Context(), set, "TIFF"); !errors.Is(err, metadata.ErrUnsupported) {
			t.Fatalf("native caption over structural tag: %v", err)
		}
		if n, err := m.changes(t.Context(), remove, "TIFF"); err != nil || len(n) != 0 {
			t.Fatalf("remove absent caption: %v %v", n, err)
		}
		d.entries = append(d.entries, tagValue(xmpTag, 1, descriptiveXMP))
		m, err = readFields(t.Context(), d)
		if err != nil || !slices.Equal(m.fields[metadata.Description], []string{"XMP description"}) {
			t.Fatalf("XMP caption: %v %v", m, err)
		}
		for _, p := range []metadata.Patch{set, remove} {
			n, err := m.changes(t.Context(), p, "TIFF")
			if err != nil || len(n) != 1 || n[xmpTag] == nil {
				t.Fatalf("existing XMP caption destinations %v, %v", n, err)
			}
		}
	}
	for _, caption := range []string{"ImageJ=notes", "Seen in ImageJ=1.54f\nimages=4", `<OME xmlns="urn:other"/>`, `<report><OME xmlns="` + omeNS + `"/></report>`} {
		m, err := readFields(t.Context(), directory{entries: []entry{tagValue(270, 2, caption+"\x00")}})
		if err != nil || !slices.Equal(m.fields[metadata.Description], []string{caption}) {
			t.Fatalf("ordinary caption %q: %v %v", caption, m, err)
		}
	}
}

func TestNativeCaptionCannotBecomeStructural(t *testing.T) {
	m, err := readFields(t.Context(), directory{})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{
		"ImageJ=1.54f\nimages=4",
		`<OME xmlns="http://www.openmicroscopy.org/Schemas/OME/2016-06"/>`,
		"<!--" + strings.Repeat("x", 64<<10) + `--><OME xmlns="http://www.openmicroscopy.org/Schemas/OME/2016-06"/>`,
	} {
		p := metadata.Patch{{Field: metadata.Description, Op: metadata.Set, Values: []string{v}}}
		if _, err := m.changes(t.Context(), p, "TIFF"); !errors.Is(err, metadata.ErrUnsupported) {
			t.Fatalf("unreadable normalized caption: %v", err)
		}
	}
}
