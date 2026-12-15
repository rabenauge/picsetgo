package jpeg

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	stdjpeg "image/jpeg"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

const (
	rdfNS = "http://www.w3.org/1999/02/22-rdf-syntax-ns#"
	dcNS  = "http://purl.org/dc/elements/1.1/"
	xmpNS = "http://ns.adobe.com/xap/1.0/"
)

func sourceJPEG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := stdjpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 9, 7)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func segmentBytes(id byte, p []byte) []byte {
	b := binary.BigEndian.AppendUint16([]byte{0xff, id}, uint16(2+len(p)))
	return append(b, p...)
}
func withSegments(file []byte, segments ...[]byte) []byte {
	b := bytes.Clone(file[:2])
	for _, seg := range segments {
		b = append(b, seg...)
	}
	return append(b, file[2:]...)
}
func TestJPEGMetadataRoundTrip(t *testing.T) {
	var r metadata.Registry
	if err := r.Register(Adapter{}); err != nil {
		t.Fatal(err)
	}
	orig := withSegments(sourceJPEG(t), segmentBytes(0xe4, []byte("unknown APP payload")))
	patch := metadata.Patch{
		{Op: metadata.Set, Field: metadata.Title, Values: []string{"Ä £ & 😀"}},
		{Op: metadata.Set, Field: metadata.Authors, Values: []string{"A", "B"}},
		{Op: metadata.Add, Field: metadata.Comments, Values: []string{"", "note"}},
	}
	var out bytes.Buffer
	if err := r.Update(t.Context(), "jpeg", bytes.NewReader(orig), &out, patch); err != nil {
		t.Fatal(err)
	}
	m, err := r.Read(t.Context(), "jpeg", bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if m.Width != 9 || m.Height != 7 || !slices.Equal(m.Fields[metadata.Title], patch[0].Values) || !slices.Equal(m.Fields[metadata.Authors], patch[1].Values) || !slices.Equal(m.Fields[metadata.Comments], patch[2].Values) {
		t.Fatalf("%+v", m)
	}
	scan := bytes.Index(orig, []byte{0xff, 0xda})
	if !bytes.HasSuffix(out.Bytes(), orig[scan:]) || !bytes.Contains(out.Bytes(), segmentBytes(0xe4, []byte("unknown APP payload"))) {
		t.Fatal("scan or APP payload changed")
	}
	var copy bytes.Buffer
	if err := r.Update(t.Context(), "jpeg", bytes.NewReader(out.Bytes()), &copy, nil); err != nil || !bytes.Equal(copy.Bytes(), out.Bytes()) {
		t.Fatal("empty patch", err)
	}
	if _, err := stdjpeg.Decode(bytes.NewReader(out.Bytes())); err != nil {
		t.Fatal(err)
	}
}
func TestXMPTranslationsAndUnknownXML(t *testing.T) {
	x := []byte(`<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns:dc="http://purl.org/dc/elements/1.1/"><rdf:Description rdf:about="" xmlns:q="urn:custom" q:id='keep'><dc:title><rdf:Alt><rdf:li xml:lang="x-default">old</rdf:li><rdf:li xml:lang='de'>Titel</rdf:li></rdf:Alt></dc:title><q:other>keep</q:other></rdf:Description></rdf:RDF>`)
	p := metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"new & safe"}}, {Op: metadata.Set, Field: metadata.Software, Values: []string{"editor"}}}
	out, err := rewriteXMP(x, p)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"<rdf:li xml:lang='de'>Titel</rdf:li>", "q:id='keep'", "<q:other>keep</q:other>"} {
		if !bytes.Contains(out, []byte(part)) {
			t.Fatal(string(out))
		}
	}
	f, err := parseXMP(out)
	if err != nil || !slices.Equal(f[metadata.Title], p[0].Values) || !slices.Equal(f[metadata.Software], p[1].Values) {
		t.Fatal(f, err, string(out))
	}
}
func TestJPEGRefusesDamagedAndExtendedEdits(t *testing.T) {
	a := Adapter{}
	orig := sourceJPEG(t)
	patch := metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"x"}}}
	for _, data := range [][]byte{orig[:len(orig)-2], withSegments(orig, segmentBytes(0xe1, []byte("http://ns.adobe.com/xmp/extension/\x00opaque")))} {
		var out bytes.Buffer
		if e := a.Rewrite(t.Context(), bytes.NewReader(data), &out, patch); e == nil || out.Len() != 0 {
			t.Fatal(e, out.Len())
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := a.Read(ctx, bytes.NewReader(orig)); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestNewFieldStorage(t *testing.T) {
	for _, standard := range []string{"EXIF", "IPTC", "XMP"} {
		a := Adapter{NewFieldStandard: standard}
		patch := metadata.Patch{{Op: metadata.Set, Field: metadata.Description, Values: []string{"caption"}}, {Op: metadata.Remove, Field: metadata.Keywords}}
		var out bytes.Buffer
		if err := a.Rewrite(t.Context(), bytes.NewReader(sourceJPEG(t)), &out, patch); err != nil {
			t.Fatal(err)
		}
		m, err := a.Read(t.Context(), &out)
		if err != nil || len(m.Native) != 1 || m.Native[0].Standard != standard || !slices.Equal(m.Fields[metadata.Description], patch[0].Values) {
			t.Fatal(standard, m, err)
		}
	}
}

func TestXMPAttributeAndEmptyDefault(t *testing.T) {
	packet := []byte(`<r:RDF xmlns:r="` + rdfNS + `" xmlns:x="` + xmpNS + `" xmlns:d="` + dcNS + `"><r:Description x:CreatorTool='before' r:about=""/><r:Description><d:title><r:Alt><r:li xml:lang="x-default"/><r:li xml:lang="fr">Titre</r:li></r:Alt></d:title></r:Description></r:RDF>`)
	p := metadata.Patch{
		{Op: metadata.Set, Field: metadata.Software, Values: []string{"A&B"}},
		{Op: metadata.Set, Field: metadata.Title, Values: []string{"T"}},
	}
	b, err := rewriteXMP(packet, p)
	if err != nil {
		t.Fatal(err)
	}
	f, err := parseXMP(b)
	if err != nil || !slices.Equal(f[metadata.Title], p[1].Values) || !slices.Equal(f[metadata.Software], p[0].Values) || !bytes.Contains(b, []byte(`<r:li xml:lang="fr">Titre</r:li>`)) {
		t.Fatal(f, err, string(b))
	}
}

func TestCOMAfterScanKeepsStuffedBytesAndRestarts(t *testing.T) {
	orig := sourceJPEG(t)
	entropy := []byte{0xff, 0, 0x41, 0xff, 0xd1, 0x22}
	tail := append(bytes.Clone(entropy), segmentBytes(0xfe, []byte{0xe9})...)
	tail = append(tail, orig[len(orig)-2:]...)
	orig = append(bytes.Clone(orig[:len(orig)-2]), tail...)
	var out bytes.Buffer
	a := Adapter{}
	p := metadata.Patch{{Op: metadata.Add, Field: metadata.Comments, Values: []string{"next"}}}
	if err := a.Rewrite(t.Context(), bytes.NewReader(orig), &out, p); err != nil {
		t.Fatal(err)
	}
	expect := append(bytes.Clone(orig[:len(orig)-2]), segmentBytes(0xfe, []byte("next"))...)
	expect = append(expect, 0xff, 0xd9)
	if !bytes.Equal(expect, out.Bytes()) {
		t.Fatal("modified original entropy or non-UTF-8 comment")
	}
	m, err := a.Read(t.Context(), &out)
	if err != nil || !slices.Equal(m.Fields[metadata.Comments], []string{"next"}) || len(m.Warnings) == 0 {
		t.Fatal(m, err)
	}
}

func FuzzJPEGMetadata(f *testing.F) {
	var src bytes.Buffer
	if err := stdjpeg.Encode(&src, image.NewGray(image.Rect(0, 0, 2, 2)), nil); err != nil {
		f.Fatal(err)
	}
	f.Add(src.Bytes())
	f.Add(withSegments(src.Bytes(), segmentBytes(0xe1, []byte(xmpHeader+`<r:RDF xmlns:r="`+rdfNS+`"/>`))))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1<<20 {
			t.Skip()
		}
		a := Adapter{}
		if _, err := a.Read(t.Context(), bytes.NewReader(b)); err != nil {
			return
		}
		var out bytes.Buffer
		if err := a.Rewrite(t.Context(), bytes.NewReader(b), &out, nil); err != nil || !bytes.Equal(out.Bytes(), b) {
			t.Fatal("empty patch changed a readable JPEG", err)
		}
	})
}

func TestNamedXMPSubject(t *testing.T) {
	packet := []byte(`<r:RDF xmlns:r="` + rdfNS + `" xmlns:x="` + xmpNS + `"><r:Description r:about="urn:test" x:CreatorTool="original"/></r:RDF>`)
	p := metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"same subject"}}, {Op: metadata.Remove, Field: metadata.Software}}
	b, err := rewriteXMP(packet, p)
	if err != nil {
		t.Fatal(err)
	}
	f, err := parseXMP(b)
	if err != nil || !slices.Equal(f[metadata.Title], p[0].Values) || bytes.Contains(b, []byte("original")) || !bytes.Contains(b, []byte("urn:test")) || bytes.Contains(b, []byte(`rdf:about=""`)) {
		t.Fatal(f, err, string(b))
	}
}

func TestAddingMetadataPreservesLeadingExif(t *testing.T) {
	a := Adapter{NewFieldStandard: "EXIF"}
	var first, next bytes.Buffer
	if err := a.Rewrite(t.Context(), bytes.NewReader(sourceJPEG(t)), &first, metadata.Patch{{Op: metadata.Set, Field: metadata.Description, Values: []string{"caption"}}}); err != nil {
		t.Fatal(err)
	}
	n := int(binary.BigEndian.Uint16(first.Bytes()[4:6])) + 4
	header := bytes.Clone(first.Bytes()[:n])
	p := metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"title"}}, {Op: metadata.Add, Field: metadata.Comments, Values: []string{"comment"}}}
	if err := (Adapter{}).Rewrite(t.Context(), &first, &next, p); err != nil || !bytes.HasPrefix(next.Bytes(), header) {
		t.Fatal("moved leading EXIF", err)
	}
}

func TestMixedNativePhotoAndRights(t *testing.T) {
	a := Adapter{NewFieldStandard: "EXIF"}
	src := sourceJPEG(t)
	var out bytes.Buffer
	p := metadata.Patch{{Field: metadata.CameraSerial, Op: metadata.Set, Values: []string{"private-id"}}, {Field: metadata.GPSLatitude, Op: metadata.Set, Values: []string{"-42.1"}}, {Field: metadata.LicenseURL, Op: metadata.Set, Values: []string{"https://example.net/"}}}
	if err := a.Rewrite(t.Context(), bytes.NewReader(src), &out, p); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out.Bytes()[6:], []byte(exifID)) || !bytes.Contains(out.Bytes(), []byte("WebStatement")) {
		t.Fatal("missing EXIF or XMP")
	}
	m, err := a.Read(t.Context(), bytes.NewReader(out.Bytes()))
	if err != nil || m.Camera == nil || m.Camera.SerialNumber != "private-id" || m.GPS == nil || *m.GPS.Latitude != -42.1 || m.Rights == nil || m.Rights.LicenseURL != "https://example.net/" {
		t.Fatal(m, err)
	}
	var clean bytes.Buffer
	if err := a.Sanitize(t.Context(), &out, &clean, metadata.RemoveGPS|metadata.RemoveCameraSerial); err != nil || bytes.Contains(clean.Bytes(), []byte("private-id")) {
		t.Fatal(err)
	}
	m, err = a.Read(t.Context(), &clean)
	if err != nil || m.GPS != nil || m.Camera != nil || m.Rights == nil {
		t.Fatal(m, err)
	}
}

func TestJFIFDensity(t *testing.T) {
	var r metadata.Registry
	if err := r.Register(Adapter{}); err != nil {
		t.Fatal(err)
	}
	jfif := []byte{'J', 'F', 'I', 'F', 0, 1, 2, 2, 0, 100, 0, 50, 1, 1, 30, 40, 50}
	image := sourceJPEG(t)
	src := withSegments(image, segmentBytes(0xe0, jfif))
	m, err := r.Read(t.Context(), "jpeg", bytes.NewReader(src))
	if err != nil || m.Technical.DPI == nil || m.Technical.DPI.X != 254 || m.Technical.DPI.Y != 127 || m.Technical.FormatVersion != "1.02" {
		t.Fatal(m, err)
	}
	if s := m.SourcesFor(metadata.XResolution); len(s) != 1 || s[0].Standard != "JFIF" || s[0].Name != "APP0" || !s[0].Selected {
		t.Fatal(s)
	}
	var updated, removed bytes.Buffer
	if err = r.Update(t.Context(), "jpeg", bytes.NewReader(src), &updated, metadata.Patch{{Op: metadata.Set, Field: "dpi", Values: []string{"300:150"}}}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(updated.Bytes(), []byte{1, 1, 44, 0, 150, 1, 1, 30, 40, 50}) || !bytes.HasSuffix(updated.Bytes(), image[2:]) {
		t.Fatal("JFIF density or payload")
	}
	if err = r.Update(t.Context(), "jpeg", &updated, &removed, metadata.Patch{{Op: metadata.Remove, Field: "dpi"}}); err != nil {
		t.Fatal(err)
	}
	m, err = r.Read(t.Context(), "jpeg", &removed)
	if err != nil || m.Technical.DPI != nil || m.Technical.PixelAspectRatio == nil || *m.Technical.PixelAspectRatio != 0.5 {
		t.Fatal("removed absolute density must preserve aspect", m, err)
	}
}

func TestCaptureCopiesAndPrivacy(t *testing.T) {
	const id = "cafebabecafebabecafebabecafebabe"
	settings := metadata.Patch{
		{Op: metadata.Set, Field: metadata.ExposureCompensation, Values: []string{"0"}},
		{Op: metadata.Set, Field: metadata.ImageID, Values: []string{id}},
	}
	place := metadata.Change{Op: metadata.Set, Field: metadata.City, Values: []string{"Berlin"}}
	exif, err := rewriteEXIF(nil, settings)
	if err != nil {
		t.Fatal(err)
	}
	iptc, err := rewriteIPTC(nil, metadata.Patch{place})
	if err != nil {
		t.Fatal(err)
	}
	xmp, err := rewriteXMP(nil, append(settings, place))
	if err != nil {
		t.Fatal(err)
	}
	orig := sourceJPEG(t)
	scan := orig[bytes.Index(orig, []byte{0xff, 0xda}):]
	data := withSegments(orig, segmentBytes(0xe1, exif), segmentBytes(0xed, iptc), segmentBytes(0xe1, append([]byte(xmpHeader), xmp...)))
	a := Adapter{}
	m, err := a.Read(t.Context(), bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Warnings) > 0 {
		t.Fatalf("identical copies: %v", m.Warnings)
	}
	place.Values = []string{"Bremen"}
	patch := metadata.Patch{{Op: metadata.Set, Field: metadata.ExposureCompensation, Values: []string{"-1/3"}}, place}
	var edited, removed, clean bytes.Buffer
	if err := a.Rewrite(t.Context(), bytes.NewReader(data), &edited, patch); err != nil {
		t.Fatal(err)
	}
	m, err = a.Read(t.Context(), bytes.NewReader(edited.Bytes()))
	if err != nil || len(m.Warnings) > 0 || m.Location == nil || m.Location.City != "Bremen" || m.Camera == nil || m.Camera.ExposureCompensation == nil || *m.Camera.ExposureCompensation != -1.0/3 {
		t.Fatal(m, err)
	}
	if err := a.Sanitize(t.Context(), bytes.NewReader(edited.Bytes()), &clean, metadata.RemoveGPS|metadata.RemoveHistory); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(clean.Bytes(), []byte(id)) || bytes.Contains(clean.Bytes(), []byte("Bremen")) {
		t.Fatal("location or capture ID survived cleanup")
	}
	remove := metadata.Patch{{Op: metadata.Remove, Field: metadata.City}, {Op: metadata.Remove, Field: metadata.ExposureCompensation}, {Op: metadata.Remove, Field: metadata.ImageID}}
	if err := a.Rewrite(t.Context(), bytes.NewReader(edited.Bytes()), &removed, remove); err != nil {
		t.Fatal(err)
	}
	m, err = a.Read(t.Context(), bytes.NewReader(removed.Bytes()))
	if err != nil || len(m.Fields) != 0 || m.Location != nil || m.Camera != nil {
		t.Fatal(m, err)
	}
	for _, out := range [][]byte{edited.Bytes(), removed.Bytes(), clean.Bytes()} {
		if !bytes.HasSuffix(out, scan) {
			t.Fatal("JPEG scan changed")
		}
	}
}

func TestJPEGCommentCopies(t *testing.T) {
	a := Adapter{}
	orig := sourceJPEG(t)
	set := func(s string) metadata.Patch {
		return metadata.Patch{{Field: metadata.Comments, Op: metadata.Set, Values: []string{s}}}
	}
	exif, err := rewriteEXIF(nil, set("private-exif"))
	if err != nil {
		t.Fatal(err)
	}
	xmp, err := rewriteXMP(nil, set("private-xmp"))
	if err != nil {
		t.Fatal(err)
	}
	input := withSegments(orig, segmentBytes(0xe1, exif), segmentBytes(0xe1, append([]byte(xmpHeader), xmp...)), segmentBytes(0xfe, []byte("private-com")))
	read := func(b []byte) *metadata.Metadata {
		m, err := a.Read(t.Context(), bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	m := read(input)
	s := m.SourcesFor(metadata.Comments)
	if len(s) != 3 || !s[0].Selected || s[0].Standard != "COM" || s[1].Standard != "XMP" || s[2].Standard != "EXIF" || !slices.Equal(m.Conflicts, []metadata.Field{metadata.Comments}) {
		t.Fatal(s, m.Conflicts)
	}
	var out bytes.Buffer
	if err := a.Rewrite(t.Context(), bytes.NewReader(input), &out, set("同じ 😊")); err != nil {
		t.Fatal(err)
	}
	m = read(out.Bytes())
	if !bytes.HasSuffix(out.Bytes(), orig[2:]) || len(m.Conflicts) != 0 || len(m.FieldSources[metadata.Comments]) != 3 || !slices.Equal(m.Fields[metadata.Comments], []string{"同じ 😊"}) {
		t.Fatal(m.FieldSources, m.Conflicts)
	}
	var clean bytes.Buffer
	if err := a.Sanitize(t.Context(), bytes.NewReader(out.Bytes()), &clean, metadata.RemoveComments); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(clean.Bytes(), []byte("private-")) || len(read(clean.Bytes()).SourcesFor(metadata.Comments)) != 0 || !bytes.HasSuffix(clean.Bytes(), orig[2:]) {
		t.Fatal("comment data survived or scan changed")
	}
	out.Reset()
	if err := a.Rewrite(t.Context(), bytes.NewReader(input), &out, metadata.Patch{{Field: metadata.Comments, Op: metadata.Remove}}); err != nil || len(read(out.Bytes()).SourcesFor(metadata.Comments)) != 0 {
		t.Fatal("remove", err)
	}
	out.Reset()
	if err := a.Rewrite(t.Context(), bytes.NewReader(input), &out, metadata.Patch{{Field: metadata.Comments, Op: metadata.Add, Values: []string{"extra"}}}); err == nil || out.Len() != 0 {
		t.Fatal("partially edited a single-value comment", err)
	}
	for _, standard := range []string{"EXIF", "XMP"} {
		out.Reset()
		if err := (Adapter{NewFieldStandard: standard}).Rewrite(t.Context(), bytes.NewReader(orig), &out, set("")); err != nil {
			t.Fatal(err)
		}
		m = read(out.Bytes())
		if s := m.SourcesFor(metadata.Comments); len(s) != 1 || s[0].Standard != standard || s[0].Values[0] != "" {
			t.Fatal(standard, s)
		}
		var updated bytes.Buffer
		if err := a.Rewrite(t.Context(), bytes.NewReader(out.Bytes()), &updated, set("updated")); err != nil {
			t.Fatal(err)
		}
		if s := read(updated.Bytes()).SourcesFor(metadata.Comments); len(s) != 1 || s[0].Standard != standard || s[0].Values[0] != "updated" {
			t.Fatal(s)
		}
	}
}
