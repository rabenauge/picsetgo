package psd_test

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	decoder "github.com/rabenauge/picsetgo/formats/psd"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/psd"
)

func swatch(t testing.TB, ext string) []byte {
	t.Helper()
	b, err := os.ReadFile("../../testimgs/psd/swatches." + ext)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func block(sig string, id uint16, data []byte) []byte {
	b := binary.BigEndian.AppendUint16([]byte(sig), id)
	b = append(b, 2, 'n', 'm', 0xe7)
	b = binary.BigEndian.AppendUint32(b, uint32(len(data)))
	b = append(b, data...)
	if len(data)%2 != 0 {
		b = append(b, 0xfe)
	}
	return b
}

func resourceSpan(b []byte) (int, int) {
	sizeAt := 30 + int(binary.BigEndian.Uint32(b[26:]))
	return sizeAt, sizeAt + 4 + int(binary.BigEndian.Uint32(b[sizeAt:]))
}

func withResources(b []byte, extra ...[]byte) []byte {
	at, end := resourceSpan(b)
	body := bytes.Join(extra, nil)
	out := binary.BigEndian.AppendUint32(bytes.Clone(b[:at]), uint32(end-at-4+len(body)))
	out = append(out, b[at+4:end]...)
	out = append(out, body...)
	return append(out, b[end:]...)
}

func TestRegistryEditPreservesPhotoshopDocument(t *testing.T) {
	var r metadata.Registry
	if err := r.Register(psd.Adapter{}); err != nil {
		t.Fatal(err)
	}
	const prop = "<d:subject><r:Bag><r:li>xmp</r:li></r:Bag></d:subject>"
	const xmp = "<r:RDF xmlns:r='http://www.w3.org/1999/02/22-rdf-syntax-ns#' xmlns:d='http://purl.org/dc/elements/1.1/'><r:Description xmlns:q='urn:fixture' q:private='test'>" + prop + "</r:Description></r:RDF>"
	iim := []byte{28, 2, 25, 0, 3, 'o', 'l', 'd', 28, 2, 210, 0, 1, 'p'}
	digest := md5.Sum(iim)
	xmpWithDigest := strings.Replace(xmp, "q:private='test'", fmt.Sprintf("q:private='test' xmlns:p='http://ns.adobe.com/photoshop/1.0/' p:LegacyIPTCDigest='%X'", digest), 1)
	private := block("MeSa", 1060, []byte{123})
	unknown := block("8BIM", 65000, []byte{4, 5, 6})
	icc := block("8BIM", 1039, []byte("profile"))
	for _, ext := range []string{"psd", "psb"} {
		t.Run(ext, func(t *testing.T) {
			orig := withResources(swatch(t, ext), private, icc, block("8BIM", 1028, iim), unknown, block("8BIM", 1060, []byte(xmpWithDigest)), block("8BIM", 1061, digest[:]))
			read := func(data []byte) *metadata.Metadata {
				t.Helper()
				m, err := r.Read(t.Context(), "psd", bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
				return m
			}
			write := func(data []byte, p metadata.Patch) []byte {
				t.Helper()
				var out bytes.Buffer
				if err := r.Update(t.Context(), "psd", bytes.NewReader(data), &out, p); err != nil {
					t.Fatal(err)
				}
				return out.Bytes()
			}
			m := read(orig)
			if m.Format != "psd" || m.Variant != strings.ToUpper(ext) || m.Width != 3 || m.Height != 2 || len(m.Warnings) == 0 || !slices.Equal(m.Fields[metadata.Keywords], []string{"xmp"}) {
				t.Fatal(m)
			}
			if s := m.SourcesFor(metadata.Keywords); len(s) != 2 || s[0].Standard != "XMP" || s[1].Standard != "IPTC" ||
				!s[0].Selected || s[1].Values[0] != "old" || !slices.Equal(m.Conflicts, []metadata.Field{metadata.Keywords}) {
				t.Fatal(s, m.Conflicts)
			}
			if !bytes.Equal(write(orig, nil), orig) {
				t.Fatal("empty patch changed original")
			}
			add := metadata.Patch{{Field: metadata.Keywords, Op: metadata.Add, Values: []string{"café"}}, {Field: metadata.Title, Op: metadata.Set, Values: []string{"東京 & Köln"}}}
			out := write(orig, add)
			at, end := resourceSpan(orig)
			newAt, newEnd := resourceSpan(out)
			if !bytes.Equal(orig[:at], out[:newAt]) || !bytes.Equal(orig[end:], out[newEnd:]) {
				t.Fatal("color-mode, layers, mask or composite changed")
			}
			for _, b := range [][]byte{private, unknown, icc} {
				if !bytes.Contains(out[newAt:newEnd], b) {
					t.Fatal("unrelated resource rewritten")
				}
			}
			m = read(out)
			if len(m.Warnings) != 0 || !slices.Equal(m.Fields[metadata.Keywords], []string{"xmp", "café"}) || !slices.Equal(m.Fields[metadata.Title], add[1].Values) {
				t.Fatal(m)
			}
			var gotIIM, gotDigest []byte
			for _, n := range m.Native {
				switch n.Standard {
				case "IPTC":
					gotIIM = n.Data
				case "Photoshop":
					if n.Name == "IPTCDigest" {
						gotDigest = n.Data
					}
				}
			}
			hash := md5.Sum(gotIIM)
			if !bytes.Contains(out, []byte(fmt.Sprintf("p:LegacyIPTCDigest='%X'", hash))) {
				t.Fatal("stale XMP digest after simultaneous XMP and IPTC edit")
			}
			if !bytes.Contains(gotIIM, []byte{28, 2, 210, 0, 1, 'p'}) || !bytes.Equal(hash[:], gotDigest) || !bytes.Contains(out, []byte("q:private='test'")) {
				t.Fatal("native data or digest")
			}
			if !bytes.Equal(write(out, add[1:]), out) {
				t.Fatal("same title changed document")
			}
			result := write(out, metadata.Patch{{Field: metadata.Keywords, Op: metadata.Remove}})
			if _, ok := read(result).Fields[metadata.Keywords]; ok {
				t.Fatal("keywords still present")
			}
			origImage, err := decoder.Decode(bytes.NewReader(orig))
			if err != nil {
				t.Fatal(err)
			}
			resultImage, err := decoder.Decode(bytes.NewReader(result))
			if err != nil {
				t.Fatal(err)
			}
			for y := range 2 {
				for x := range 3 {
					if origImage.At(x, y) != resultImage.At(x, y) {
						t.Fatal("changed pixel", x, y)
					}
				}
			}
		})
	}
}

func TestIPTCDestinationAndUnsafeEdits(t *testing.T) {
	orig := swatch(t, "psd")
	a := psd.Adapter{NewFieldStandard: "IPTC"}
	title := metadata.Patch{{Field: metadata.Title, Op: metadata.Set, Values: []string{"café"}}}
	var dst bytes.Buffer
	if err := a.Rewrite(t.Context(), bytes.NewReader(orig), &dst, title); err != nil {
		t.Fatal(err)
	}
	m, err := a.Read(t.Context(), bytes.NewReader(dst.Bytes()))
	if err != nil || !slices.Equal(m.Fields[metadata.Title], title[0].Values) {
		t.Fatal(m, err)
	}
	if !slices.ContainsFunc(m.Native, func(n metadata.NativeBlock) bool { return n.Standard == "IPTC" }) {
		t.Fatal("missing IIM")
	}
	if slices.ContainsFunc(m.Native, func(n metadata.NativeBlock) bool { return n.Standard == "XMP" }) {
		t.Fatal("unexpected XMP")
	}
	var dated, complete bytes.Buffer
	if err := a.Rewrite(t.Context(), bytes.NewReader(orig), &dated, metadata.Patch{{Field: metadata.DateCreated, Op: metadata.Set, Values: []string{"2024-02-29"}}}); err != nil {
		t.Fatal(err)
	}
	if err := (psd.Adapter{}).Rewrite(t.Context(), &dated, &complete, metadata.Patch{{Field: metadata.TimeCreated, Op: metadata.Set, Values: []string{"03:04:05+00:00"}}}); err != nil {
		t.Fatal(err)
	}
	withTime, err := a.Read(t.Context(), &complete)
	if err != nil {
		t.Fatal(err)
	}
	if sources := withTime.SourcesFor(metadata.TimeCreated); len(sources) != 1 || sources[0].Standard != "IPTC" {
		t.Fatal(sources)
	}
	iim := []byte{28, 2, 5, 0, 1, 'a'}
	ib := block("8BIM", 1028, iim)
	other := block("8BIM", 1028, []byte{28, 2, 5, 0, 1, 'b'})
	dup, err := a.Read(t.Context(), bytes.NewReader(withResources(orig, ib, other)))
	if err != nil {
		t.Fatal(err)
	}
	if s := dup.SourcesFor(metadata.Title); len(s) != 2 || !s[0].Selected || s[1].Values[0] != "b" || !slices.Equal(dup.Conflicts, []metadata.Field{metadata.Title}) {
		t.Fatal(s, dup.Conflicts)
	}
	for _, tc := range []struct {
		name  string
		data  []byte
		patch metadata.Patch
	}{
		{"duplicate", withResources(orig, ib, ib), title},
		{"incorrect digest", withResources(orig, ib, block("8BIM", 1061, make([]byte, 16))), title},
		{"length", withResources(orig, ib), metadata.Patch{{Field: metadata.Title, Op: metadata.Set, Values: []string{strings.Repeat("x", 65)}}}},
		{"wide XMP", withResources(orig, block("8BIM", 1060, []byte{255, 254, 60, 0})), title},
		{"unsupported IPTC field", orig, metadata.Patch{{Field: metadata.Software, Op: metadata.Set, Values: []string{"app"}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dst.Reset()
			if err := a.Rewrite(t.Context(), bytes.NewReader(tc.data), &dst, tc.patch); !errors.Is(err, metadata.ErrUnsupported) || dst.Len() != 0 {
				t.Fatal(err, dst.Len())
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := a.Rewrite(ctx, bytes.NewReader(orig), &dst, title); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestDocumentFieldCapabilities(t *testing.T) {
	a := psd.Adapter{}
	caps := a.Capabilities()
	for _, field := range []metadata.Field{metadata.Title, metadata.Description, metadata.Authors, metadata.Keywords} {
		if c := caps.Fields[field]; !c.Read || !c.Set || !c.Remove {
			t.Fatalf("missing field operations for %s", field)
		}
	}
	for _, field := range []metadata.Field{metadata.Software, metadata.Copyright} {
		if !caps.Fields[field].Read {
			t.Fatalf("missing readable field %s", field)
		}
		if err := a.ValidatePatch(metadata.Patch{{Op: metadata.Remove, Field: field}}); !errors.Is(err, metadata.ErrUnsupported) {
			t.Fatalf("read-only field %s: %v", field, err)
		}
	}
}

func TestTypedTitleCannotBeShadowed(t *testing.T) {
	xmp := []byte(`<r:RDF xmlns:r="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns:d="http://purl.org/dc/elements/1.1/" xmlns:q="urn:fixture"><q:Image r:about="" d:title="original"/></r:RDF>`)
	b := withResources(swatch(t, "psd"), block("8BIM", 1060, xmp))
	for _, ch := range []metadata.Change{{Field: metadata.Title, Op: metadata.Set, Values: []string{"edited"}}, {Field: metadata.Title, Op: metadata.Remove}} {
		var dst bytes.Buffer
		err := (psd.Adapter{}).Rewrite(t.Context(), bytes.NewReader(b), &dst, metadata.Patch{ch})
		if !errors.Is(err, metadata.ErrUnsupported) || dst.Len() != 0 {
			t.Fatalf("ambiguous %s wrote %d bytes: %v", ch.Op, dst.Len(), err)
		}
	}
}

func TestProfileCountsTowardMetadataLimit(t *testing.T) {
	b := withResources(swatch(t, "psb"), block("8BIM", 1039, make([]byte, 16<<20)))
	var output bytes.Buffer
	p := metadata.Patch{{Field: metadata.Title, Op: metadata.Set, Values: []string{"new"}}}
	if err := (psd.Adapter{}).Rewrite(t.Context(), bytes.NewReader(b), &output, p); !errors.Is(err, metadata.ErrUnsupported) || output.Len() != 0 {
		t.Fatalf("adding XMP to a full metadata section wrote %d bytes: %v", output.Len(), err)
	}
}

func FuzzPSDPreservation(f *testing.F) {
	for _, ext := range []string{"psd", "psb"} {
		f.Add(swatch(f, ext))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1<<20 {
			return
		}
		a := psd.Adapter{}
		if _, err := a.Read(t.Context(), bytes.NewReader(b)); err != nil {
			return
		}
		var dst bytes.Buffer
		if err := a.Rewrite(t.Context(), bytes.NewReader(b), &dst, nil); err != nil || !bytes.Equal(b, dst.Bytes()) {
			t.Fatal("empty patch", err)
		}
		dst.Reset()
		if err := a.Rewrite(t.Context(), bytes.NewReader(b), &dst, metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"test"}}}); err != nil {
			return
		}
		_, before := resourceSpan(b)
		_, after := resourceSpan(dst.Bytes())
		if !bytes.Equal(b[before:], dst.Bytes()[after:]) {
			t.Fatalf("changed layer or composite bytes, offsets %d and %d", before, after)
		}
	})
}

func TestPrivacyResources(t *testing.T) {
	for _, ext := range []string{"psd", "psb"} {
		src := swatch(t, ext)
		_, end := resourceSpan(src)
		data := withResources(src, block("8BIM", 1036, []byte("private-thumb")), block("8BIM", 1028, []byte("\x1c\x02\x50\x00\x07private\x1c\x02\x74\x00\x03CC0")))
		var r metadata.Registry
		if err := r.Register(psd.Adapter{}); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := r.Sanitize(t.Context(), "psd", bytes.NewReader(data), &out, metadata.RemovePersonalData|metadata.KeepCopyright); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(out.Bytes(), []byte("private")) || !bytes.Contains(out.Bytes(), []byte("CC0")) || !bytes.HasSuffix(out.Bytes(), src[end:]) {
			t.Fatal("PSD resources or image")
		}
	}
}

func TestResourcePhoto(t *testing.T) {
	p := metadata.Patch{{Field: metadata.ISO, Op: metadata.Set, Values: []string{"100"}}}
	exif, err := packet.RewriteEXIF(nil, p, 65535)
	if err != nil {
		t.Fatal(err)
	}
	src := withResources(swatch(t, "psd"), block("8BIM", 1058, exif))
	var out bytes.Buffer
	a := psd.Adapter{}
	p[0].Values = []string{"250"}
	if err := a.Rewrite(t.Context(), bytes.NewReader(src), &out, p); err != nil {
		t.Fatal(err)
	}
	m, err := a.Read(t.Context(), &out)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range m.Native {
		if n.Standard == "EXIF" {
			fields, err := packet.ParseEXIF(n.Data, 65535)
			if err != nil || !slices.Equal(fields[metadata.ISO], []string{"250"}) {
				t.Fatal(fields, err)
			}
			return
		}
	}
	t.Fatal("missing EXIF")
}

func TestPhotoshopResolutionResource(t *testing.T) {
	r := new(metadata.Registry)
	if err := r.Register(psd.Adapter{}); err != nil {
		t.Fatal(err)
	}
	base := swatch(t, "psb")
	at, end := resourceSpan(base)
	plain := append(bytes.Clone(base[:at]), 0, 0, 0, 0)
	plain = append(plain, base[end:]...)
	dpi := []byte{0, 72, 0, 0, 0, 2, 0, 1, 0, 144, 0, 0, 0, 2, 0, 1}
	src := withResources(plain, block("8BIM", 1005, dpi))
	m, err := r.Read(t.Context(), "psd", bytes.NewReader(src))
	if err != nil || m.Technical.DPI == nil || m.Technical.DPI.X != 72 || m.Technical.DPI.Y != 144 {
		t.Fatal("missing Photoshop resolution", err)
	}
	var out, clean bytes.Buffer
	if err = r.Update(t.Context(), "psd", bytes.NewReader(src), &out, metadata.Patch{{Op: metadata.Set, Field: "dpi", Values: []string{"300.5:200"}}}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out.Bytes(), []byte{1, 44, 128, 0, 0, 2, 0, 1, 0, 200, 0, 0, 0, 2, 0, 1}) || !bytes.HasSuffix(out.Bytes(), base[end:]) {
		t.Fatal("wrong 16.16 density or changed display units or composite")
	}
	if err = r.Update(t.Context(), "psd", &out, &clean, metadata.Patch{{Op: metadata.Remove, Field: "dpi"}}); err != nil {
		t.Fatal(err)
	}
	m, err = r.Read(t.Context(), "psd", &clean)
	if err != nil || m.Technical.DPI != nil || bytes.Contains(clean.Bytes(), []byte("8BIM\x03\xed")) {
		t.Fatal("resolution still present", err)
	}
}

func TestPhotoshopCommentCopies(t *testing.T) {
	set := func(s string) metadata.Patch {
		return metadata.Patch{{Field: metadata.Comments, Op: metadata.Set, Values: []string{s}}}
	}
	exif, err := packet.RewriteEXIF(nil, set("private-exif"), 65535)
	if err != nil {
		t.Fatal(err)
	}
	xmp, err := packet.RewriteXMP(nil, set("private-xmp"), 65535)
	if err != nil {
		t.Fatal(err)
	}
	src := withResources(swatch(t, "psd"), block("8BIM", 1058, exif), block("8BIM", 1060, xmp))
	a := psd.Adapter{}
	m, err := a.Read(t.Context(), bytes.NewReader(src))
	if err != nil || len(m.Conflicts) != 1 || len(m.SourcesFor(metadata.Comments)) != 2 {
		t.Fatal(m.FieldSources, err)
	}
	var out bytes.Buffer
	if err := a.Rewrite(t.Context(), bytes.NewReader(src), &out, set("new")); err != nil {
		t.Fatal(err)
	}
	m, err = a.Read(t.Context(), &out)
	if err != nil || len(m.Conflicts) != 0 || len(m.SourcesFor(metadata.Comments)) != 2 || m.Fields[metadata.Comments][0] != "new" {
		t.Fatal(m.FieldSources, err)
	}
}
