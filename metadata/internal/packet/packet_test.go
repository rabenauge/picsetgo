package packet

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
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
	for _, f := range []metadata.Field{metadata.Description, metadata.Software, metadata.Authors, metadata.Copyright, metadata.Comments} {
		if !SupportsEXIFField(f) {
			t.Fatalf("missing EXIF support for %s", f)
		}
	}
	for _, f := range []metadata.Field{metadata.Title, metadata.Keywords} {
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

func TestPhotoXMPInterop(t *testing.T) {
	raw := []byte(`<rdf:RDF xmlns:rdf="` + rdfNS + `"><rdf:Description xmlns:exif="http://ns.adobe.com/exif/1.0/" xmlns:cc="http://creativecommons.org/ns#" exif:GPSLatitude="33,52,30S" exif:DateTimeOriginal="2024-06-02T18:17:16+02:00" exif:GPSAltitude="9/2" exif:GPSAltitudeRef="1"><exif:ISOSpeedRatings><rdf:Seq><rdf:li>200</rdf:li></rdf:Seq></exif:ISOSpeedRatings><cc:license rdf:resource="https://example.net/"/><exif:Flash rdf:parseType="Resource"><exif:Fired>True</exif:Fired><exif:Mode>1</exif:Mode></exif:Flash></rdf:Description></rdf:RDF>`)
	f, err := ParseXMP(raw, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[metadata.Field]string{metadata.GPSLatitude: "-33.875", metadata.ISO: "200", metadata.GPSAltitude: "-4.5", metadata.Flash: "9", metadata.License: "https://example.net/", metadata.DateTimeOriginal: "2024:06:02 18:17:16", metadata.OffsetTimeOriginal: "+02:00"} {
		if !slices.Equal(f[k], []string{want}) {
			t.Errorf("%s %v", k, f[k])
		}
	}
	out, err := RewriteXMP(raw, metadata.Patch{{Field: metadata.GPSAltitude, Op: metadata.Set, Values: []string{"2"}}, {Field: metadata.OffsetTimeOriginal, Op: metadata.Remove}}, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	next, err := ParseXMP(out, 1<<20)
	if err != nil || !slices.Equal(next[metadata.GPSAltitude], []string{"2"}) || len(next[metadata.OffsetTimeOriginal]) > 0 {
		t.Fatal(next, err)
	}
}

func TestNativePhotoEXIF(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.BigEndian, binary.LittleEndian} {
		b := make([]byte, 14)
		copy(b, "II")
		if order == binary.BigEndian {
			copy(b, "MM")
		}
		order.PutUint16(b[2:], 42)
		order.PutUint32(b[4:], 8)
		fields := metadata.Fields{metadata.Description: {"unchanged"}, metadata.CameraModel: {"Test camera"}, metadata.LensSerial: {"hidden"}, metadata.ExposureTime: {"1/125"}, metadata.FNumber: {"2.8"}, metadata.GPSLatitude: {"-33.875"}, metadata.GPSLongitude: {"151.25"}, metadata.GPSAltitude: {"-7.5"}, metadata.GPSDirection: {"250"}, metadata.GPSDirectionRef: {"M"}, metadata.ISO: {"400"}, metadata.Orientation: {"6"}, metadata.Flash: {"0"}}
		var p metadata.Patch
		for f, v := range fields {
			p = append(p, metadata.Change{Field: f, Op: metadata.Set, Values: v})
		}
		body, err := RewriteEXIF(b, p, 65535)
		if err != nil {
			t.Fatal(err)
		}
		check := func(body []byte) {
			m, err := ParseEXIF(body, 65535)
			if err != nil || len(m) != len(fields) {
				t.Fatal(m, err)
			}
			for f, v := range fields {
				if !slices.Equal(m[f], v) {
					t.Errorf("%s %s: %v want %v", order, f, m[f], v)
				}
			}
		}
		check(body)
		body, err = RewriteEXIF(body, metadata.Patch{{Field: metadata.GPSLatitude, Op: metadata.Remove}, {Field: metadata.LensSerial, Op: metadata.Remove}, {Field: metadata.GPSAltitude, Op: metadata.Set, Values: []string{"0"}}}, 65535)
		if err != nil {
			t.Fatal(err)
		}
		delete(fields, metadata.GPSLatitude)
		delete(fields, metadata.LensSerial)
		fields[metadata.GPSAltitude] = []string{"0"}
		check(body)
		dir, _ := readExifDirectory(body, 65535)
		for _, e := range dir.entries {
			if order.Uint16(e) == 0x8825 {
				order.PutUint32(e[8:], 0xffffffff)
			}
		}
		if _, err := RewriteEXIF(body, metadata.Patch{{Field: metadata.GPSLatitude, Op: metadata.Set, Values: []string{"0"}}}, 65535); err == nil {
			t.Fatal("overwrote invalid GPS pointer")
		}
	}
}

func TestPhotoAuxXMP(t *testing.T) {
	raw := []byte(`<rdf:RDF xmlns:rdf="` + rdfNS + `"><rdf:Description xmlns:aux="` + auxNS + `" aux:Lens="50mm" aux:SerialNumber="old" aux:LensSerialNumber="lens-id"/></rdf:RDF>`)
	f, err := ParseXMP(raw, 65535)
	if err != nil || !slices.Equal(f[metadata.CameraSerial], []string{"old"}) || !slices.Equal(f[metadata.LensSerial], []string{"lens-id"}) || !slices.Equal(f[metadata.LensModel], []string{"50mm"}) {
		t.Fatal(f, err)
	}
	out, err := RewriteXMP(raw, metadata.Patch{{Field: metadata.CameraSerial, Op: metadata.Set, Values: []string{"new"}}}, 65535)
	if err != nil || bytes.Contains(out, []byte("old")) || !bytes.Contains(out, []byte("new")) {
		t.Fatal(string(out), err)
	}
}

func TestXMPContactEditsPreserveSiblings(t *testing.T) {
	b := []byte(`<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description xmlns:i="http://iptc.org/std/Iptc4xmpCore/1.0/xmlns/" xmlns:p="http://ns.adobe.com/photoshop/1.0/" p:Source="Archive"><i:CreatorContactInfo rdf:parseType="Resource"><i:CiEmailWork>old@example.org</i:CiEmailWork><i:CiTelWork>1234</i:CiTelWork></i:CreatorContactInfo></rdf:Description></rdf:RDF>`)
	f, err := ParseXMP(b, 65535)
	if err != nil || !slices.Equal(f["contact"], []string{"old@example.org"}) || !slices.Equal(f["source"], []string{"Archive"}) {
		t.Fatal(f, err)
	}
	out, err := RewriteXMP(b, metadata.Patch{{Field: "website", Op: metadata.Set, Values: []string{"https://example.net"}}, {Field: "contact", Op: metadata.Remove}}, 65535)
	if err != nil || bytes.Contains(out, []byte("old@example")) || !bytes.Contains(out, []byte("<i:CiTelWork>1234</i:CiTelWork>")) || bytes.Count(out, []byte("CreatorContactInfo")) != 2 {
		t.Fatal(string(out), err)
	}
	fields, err := ParseXMP(out, 65535)
	if err != nil || !slices.Equal(fields["website"], []string{"https://example.net"}) {
		t.Fatal(fields, err)
	}
}
func TestIIMAttribution(t *testing.T) {
	b := []byte{28, 2, 110, 0, 3, 'A', 'd', 'a', 28, 2, 115, 0, 3, 'N', 'Y', 'C'}
	f, err := ParseIIM(b, 65535)
	if err != nil || !slices.Equal(f["credit"], []string{"Ada"}) || !slices.Equal(f["source"], []string{"NYC"}) {
		t.Fatal(f, err)
	}
	out, err := RewriteIIM(b, metadata.Patch{{Field: "credit", Op: metadata.Set, Values: []string{"Bob"}}}, 65535)
	if err != nil || !bytes.Equal(out, bytes.Replace(b, []byte("Ada"), []byte("Bob"), 1)) {
		t.Fatal(out, err)
	}
}

func TestCaptureNativeTags(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	values := metadata.Fields{"whiteBalance": {"0"}, "meteringMode": {"5"}, "exposureProgram": {"1"}, "exposureCompensation": {"-1/3"}, "focusDistance": {"infinity"}, "focalLength35mm": {"85"}, "imageID": {id}, "focalPlaneXResolution": {"2000"}, "focalPlaneYResolution": {"2000"}, "focalPlaneResolutionUnit": {"3"}}
	var p metadata.Patch
	for f, v := range values {
		p = append(p, metadata.Change{Op: metadata.Set, Field: f, Values: v})
	}
	for _, header := range []string{"II*\x00\x08\x00\x00\x00", "MM\x00*\x00\x00\x00\x08"} {
		b, err := RewriteEXIF(append([]byte(header), make([]byte, 6)...), p, 65535)
		if err != nil {
			t.Fatal(err)
		}
		m, err := ParseEXIF(b, 65535)
		if err != nil {
			t.Fatal(err)
		}
		for f, v := range values {
			if !slices.Equal(m[f], v) {
				t.Errorf("%s = %v", f, m[f])
			}
		}
		root, err := readExifDirectory(b, 65535)
		if err != nil {
			t.Fatal(err)
		}
		d := PhotoDirectory{Data: b, Order: root.order, Entries: root.entries}
		rows, _, err := d.child(0x8769)
		if err != nil {
			t.Fatal(err)
		}
		tags := map[uint16]uint16{0xa403: 3, 0x9207: 3, 0x8822: 3, 0x9204: 10, 0x9206: 5, 0xa405: 3, 0xa420: 2, 0xa20e: 5, 0xa20f: 5, 0xa210: 3}
		for _, row := range rows {
			tag := d.Order.Uint16(row)
			v := d.raw(row, tags[tag])
			if len(v) == 0 {
				t.Fatalf("invalid type for %x", tag)
			}
			if tag == 0x9204 && (int32(d.Order.Uint32(v)) != -1 || d.Order.Uint32(v[4:]) != 3) {
				t.Fatal("signed bias", v)
			}
			if tag == 0x9206 && d.Order.Uint32(v) != 0xffffffff {
				t.Fatal("infinity", v)
			}
			delete(tags, tag)
		}
		if len(tags) != 0 {
			t.Fatal("missing tags", tags)
		}
	}
}

func TestLocationDatasets(t *testing.T) {
	for id, f := range map[byte]metadata.Field{90: "city", 92: "locationDescription", 95: "region", 101: "country"} {
		b := []byte{0x1c, 2, id, 0, 1, 'X'}
		v, err := ParseIIM(b, 65535)
		if err != nil || !slices.Equal(v[f], []string{"X"}) {
			t.Fatal(f, v, err)
		}
		out, err := RewriteIIM(b, metadata.Patch{{Op: metadata.Set, Field: f, Values: []string{"Y"}}}, 65535)
		if err != nil || !bytes.Contains(out, []byte{0x1c, 2, id, 0, 1, 'Y'}) {
			t.Fatal(f, out, err)
		}
	}
}

func TestSignedPhotoPrecision(t *testing.T) {
	for _, value := range []string{"-2.3333333333333335", "3.14159265359", "-2147483648"} {
		p := metadata.Patch{{Op: metadata.Set, Field: metadata.ExposureCompensation, Values: []string{value}}}
		b, err := RewriteEXIF(nil, p, 65535)
		if err != nil {
			t.Fatal(value, err)
		}
		fields, err := ParseEXIF(b, 65535)
		if err != nil {
			t.Fatal(err)
		}
		m := (&metadata.Metadata{Fields: fields}).WithDetails()
		want, _ := metadata.Number(value)
		if m.Camera == nil || m.Camera.ExposureCompensation == nil || math.Abs(*m.Camera.ExposureCompensation-want) > 1e-8 {
			t.Fatal(value, fields)
		}
	}
}

func TestXMPSublocationOnImage(t *testing.T) {
	const prefix = `<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description xmlns:i="http://iptc.org/std/Iptc4xmpCore/1.0/xmlns/"><i:CreatorContactInfo rdf:parseType="Resource"><i:CiTelWork>1234</i:CiTelWork>`
	const suffix = `</i:CreatorContactInfo></rdf:Description></rdf:RDF>`
	for _, input := range []string{"", prefix + suffix, prefix + "<i:Location>Old</i:Location>" + suffix} {
		var data []byte
		if input != "" {
			data = []byte(input)
		}
		if strings.Contains(input, "Old") {
			m, err := ParseXMP(data, 4096)
			if err != nil || !slices.Equal(m[metadata.LocationDescription], []string{"Old"}) {
				t.Fatal(m, err)
			}
		}
		out, err := RewriteXMP(data, metadata.Patch{{Field: metadata.LocationDescription, Op: metadata.Set, Values: []string{"Park"}}}, 4096)
		if err != nil {
			t.Fatal(err)
		}
		p, err := openXMP(out, 4096)
		if err != nil {
			t.Fatal(err)
		}
		typ := propertyType{field: metadata.LocationDescription, name: xml.Name{Space: iptcNS, Local: "Location"}}
		props := p.descriptions[0].properties(typ, nil)
		if len(props) != 1 || props[0].node.text.String() != "Park" || bytes.Contains(out, []byte("Old")) || (input != "" && !bytes.Contains(out, []byte("<i:CiTelWork>1234</i:CiTelWork>"))) {
			t.Errorf("unexpected location or changed contact: %s", out)
		}
	}
}
