package packet

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func TestContainerPacketLimits(t *testing.T) {
	value := strings.Repeat("x", 70_000)
	patch := metadata.Patch{{Field: metadata.Description, Op: metadata.Set, Values: []string{value}}}
	for _, tc := range []struct {
		name    string
		rewrite func([]byte, metadata.Patch, int) ([]byte, error)
		parse   func([]byte, int) (metadata.Fields, error)
	}{
		{"EXIF", RewriteEXIF, ParseEXIF},
		{"XMP", RewriteXMP, ParseXMP},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, err := tc.rewrite(nil, patch, 16<<20)
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "EXIF" && !bytes.HasPrefix(b, []byte{'I', 'I', 42, 0}) {
				t.Fatal("expected bare little-endian TIFF")
			}
			fields, err := tc.parse(b, len(b))
			if err != nil || !slices.Equal(fields[metadata.Description], patch[0].Values) {
				t.Fatalf("field round trip failed: %v", err)
			}
			if _, err := tc.parse(b, len(b)-1); err == nil {
				t.Fatal("accepted oversized packet")
			}
			if _, err := tc.rewrite(nil, patch, len(b)-1); !errors.Is(err, metadata.ErrUnsupported) {
				t.Fatalf("oversized rewrite: %v", err)
			}
		})
	}
}

func TestEXIFDirectoryCountCannotOverflow(t *testing.T) {
	const entries = 65535
	tiff := make([]byte, 8+2+entries*12+4)
	copy(tiff, []byte{'I', 'I', 42, 0, 8, 0, 0, 0, 255, 255})
	for i := 0; i < entries; i++ {
		binary.LittleEndian.PutUint16(tiff[10+i*12:], 0xffff)
	}
	p := metadata.Patch{{Field: metadata.Description, Op: metadata.Set, Values: []string{"x"}}}
	if _, err := RewriteEXIF(tiff, p, 16<<20); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatalf("adding a 65536th IFD entry: %v", err)
	}
}

func TestXMPBoundsXMLTree(t *testing.T) {
	b := []byte(`<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">` + strings.Repeat("<a/>", 65536) + "</rdf:RDF>")
	if _, err := ParseXMP(b, 16<<20); err == nil {
		t.Fatal("accepted an oversized XML tree")
	}
}

func TestXMPRejectsUnrecoverableRewrite(t *testing.T) {
	// This graph fits the reader's budget until the new property is added.
	b := []byte(`<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">` + strings.Repeat("<a/>", 65534) + "</rdf:RDF>")
	if _, err := ParseXMP(b, 16<<20); err != nil {
		t.Fatal(err)
	}
	p := metadata.Patch{{Field: metadata.Title, Op: metadata.Set, Values: []string{"x"}}}
	if _, err := RewriteXMP(b, p, 16<<20); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatalf("generated unreadable XMP: %v", err)
	}
}

func TestXMPRejectsInvalidPatchText(t *testing.T) {
	p := metadata.Patch{{Field: metadata.Title, Op: metadata.Set, Values: []string{"name\x01"}}}
	if _, err := RewriteXMP(nil, p, 16<<20); !errors.Is(err, metadata.ErrInvalidPatch) {
		t.Fatalf("invalid XML text: %v", err)
	}
}

func TestXMPUnchangedAttributeAtByteLimit(t *testing.T) {
	b := []byte(`<r:RDF xmlns:r="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns:d="http://purl.org/dc/elements/1.1/"><r:Description d:title="Caption"/></r:RDF>`)
	p := metadata.Patch{{Field: metadata.Title, Op: metadata.Set, Values: []string{"Caption"}}}
	got, err := RewriteXMP(b, p, len(b))
	if err != nil || !bytes.Equal(b, got) {
		t.Fatalf("unchanged XMP attribute at byte limit: %v", err)
	}
}

func TestXMPTypedSubjectProperties(t *testing.T) {
	const graph = `<r:RDF xmlns:r="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns:d="http://purl.org/dc/elements/1.1/" xmlns:q="urn:custom">`
	for _, tc := range []struct{ name, subjects string }{
		{"attribute", `<q:Image d:title="Old"/>`},
		{"element", `<q:Image><d:title>Old</d:title></q:Image>`},
		{"mixed", `<r:Description d:title="Standard"/><q:Image d:title="Typed"/>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(graph + tc.subjects + "</r:RDF>")
			fields, err := ParseXMP(data, len(data))
			value, present := fields[metadata.Title]
			if err != nil || !present || value != nil {
				t.Errorf("typed title: present=%v, value=%v, error=%v", present, value, err)
			}
			patch := metadata.Patch{{Field: metadata.Title, Op: metadata.Set, Values: []string{"New"}}}
			if _, err := RewriteXMP(data, patch, 4096); !errors.Is(err, metadata.ErrUnsupported) {
				t.Errorf("editing a typed title: %v", err)
			}
		})
	}
	typed := `<q:Image r:about="another" q:title="preserve"/>`
	data := graph + typed + `<r:Description><d:title>Old</d:title></r:Description></r:RDF>`
	patch := metadata.Patch{{Field: metadata.Title, Op: metadata.Set, Values: []string{"New"}}}
	got, err := RewriteXMP([]byte(data), patch, 4096)
	if err != nil || !bytes.Contains(got, []byte(typed)) {
		t.Fatalf("editing beside an unrelated typed subject: %q, %v", got, err)
	}
	fields, err := ParseXMP(got, 4096)
	if err != nil || !slices.Equal(fields[metadata.Title], []string{"New"}) {
		t.Fatalf("edited title: %v, %v", fields, err)
	}
}

func TestXMPAttributeBudget(t *testing.T) {
	const prefix = `<r:RDF xmlns:r="http://www.w3.org/1999/02/22-rdf-syntax-ns#" `
	const limit = 16 << 20
	// Equal signs within an attribute value do not introduce new attributes.
	legal := []byte(prefix + `x="` + strings.Repeat("=", 400000) + `"/>`)
	if _, err := ParseXMP(legal, limit); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString(prefix)
	for i := 0; i < 65536; i++ {
		fmt.Fprintf(&b, " x%d=''", i)
	}
	b.WriteString("/>")
	if _, err := ParseXMP([]byte(b.String()), limit); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatalf("too many attributes: %v", err)
	}
}

func TestSupportsEXIFField(t *testing.T) {
	for _, f := range []metadata.Field{metadata.Description, metadata.Software, metadata.Authors, metadata.Copyright} {
		if !SupportsEXIFField(f) {
			t.Fatalf("missing EXIF support for %s", f)
		}
	}
	for _, f := range []metadata.Field{metadata.Title, metadata.Keywords, metadata.Comments} {
		if SupportsEXIFField(f) {
			t.Fatalf("unexpected EXIF support for %s", f)
		}
	}
}

func TestEXIFRewriteRespectsSharedTextBudget(t *testing.T) {
	// Two tags reference the same 100-byte ASCII value after IFD0.
	tiff := make([]byte, 38+100)
	copy(tiff, []byte{'I', 'I', 42, 0, 8, 0, 0, 0, 2, 0})
	for i, tag := range []uint16{0x010e, 0x8298} {
		entry := tiff[10+12*i:]
		binary.LittleEndian.PutUint16(entry, tag)
		binary.LittleEndian.PutUint16(entry[2:], 2)
		binary.LittleEndian.PutUint32(entry[4:], 100)
		binary.LittleEndian.PutUint32(entry[8:], 38)
	}
	p := metadata.Patch{{Field: metadata.Software, Op: metadata.Set, Values: []string{"x"}}}
	if _, err := RewriteEXIF(tiff, p, 200); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatalf("generated unreadable EXIF: %v", err)
	}
}
