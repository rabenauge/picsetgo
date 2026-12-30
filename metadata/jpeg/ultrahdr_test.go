package jpeg

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"testing"

	"github.com/rabenauge/picsetgo/internal/jpegstream"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	"github.com/rabenauge/picsetgo/internal/ultrahdr"
	"github.com/rabenauge/picsetgo/metadata"
)

// Use both MPF and XMP so either stale declaration can be detected even when
// the reader successfully finds the map through the other one.
func hdrPair(t *testing.T, o binary.ByteOrder) []byte {
	t.Helper()
	pair := testfixture.MPO(t, o)
	end := int(o.Uint32(pair[64:]))
	xmp := func(attrs, body string) []byte {
		return segmentBytes(0xe1, []byte(xmpHeader+`<rdf:RDF xmlns:rdf="`+rdfNS+`"><rdf:Description xmlns:g="`+ultrahdr.GainNS+`" xmlns:d="`+dcNS+`" xmlns:p="urn:custom" p:GPSLatitude="private" p:extra="untouched" d:rights="notice" g:Version="1.0" `+attrs+`>`+body+`</rdf:Description></rdf:RDF>`))
	}
	gain := withSegments(pair[end+1:], xmp(`g:HDRCapacityMax="2" g:GainMapMax="1" g:Gamma="1.1"`, ""))
	body := fmt.Sprintf(`<c:Directory xmlns:c="http://ns.google.com/photos/1.0/container/" xmlns:i="http://ns.google.com/photos/1.0/container/item/"><rdf:Seq><rdf:li><c:Item i:Semantic="Primary" i:Mime="image/jpeg" i:Padding="1"/></rdf:li><rdf:li><c:Item i:Semantic="GainMap" i:Mime="image/jpeg" p:Length='%d' i:Length = '%d'/></rdf:li></rdf:Seq></c:Directory>`, len(gain), len(gain))
	seg := xmp("", body)
	o.PutUint32(pair[64:], uint32(end+len(seg)))
	o.PutUint32(pair[80:], uint32(len(gain)))
	o.PutUint32(pair[84:], uint32(end+len(seg)+1-10))
	base := append(bytes.Clone(pair[:92]), seg...)
	base = append(base, pair[92:end+1]...)
	return append(base, gain...)
}

func TestUltraHDREdits(t *testing.T) {
	a := Adapter{}
	for _, o := range []binary.ByteOrder{binary.BigEndian, binary.LittleEndian} {
		data := hdrPair(t, o)
		read := func(b []byte) *metadata.Metadata {
			t.Helper()
			m, err := a.Read(t.Context(), bytes.NewReader(b))
			if err != nil || m.HDR == nil || m.HDR.GainMap == nil {
				t.Fatalf("missing gain map: %v, %+v", err, m)
			}
			g := m.HDR.GainMap
			base := bytes.Index(b, []byte("MPF\x00")) + 4
			entries, err := jpegstream.MPIndex(b[base:base+82], int64(base))
			if err != nil || len(entries) != 2 || entries[0].Size != int64(g.Offset-1) || entries[1].Offset != int64(g.Offset) || entries[1].Size != int64(g.Size) || g.Offset+g.Size != len(b) || g.Gamma[0] != 1.1 {
				t.Fatalf("MPF=%+v, XMP=%+v, err=%v", entries, g, err)
			}
			return m
		}
		before := read(data).HDR.GainMap
		patch := metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"sunset"}}}
		var out bytes.Buffer
		if err := a.Rewrite(t.Context(), bytes.NewReader(data), &out, patch); err != nil {
			t.Fatal(err)
		}
		m := read(out.Bytes())
		if len(m.Fields[metadata.Title]) != 1 || m.Fields[metadata.Title][0] != "sunset" || !bytes.HasSuffix(out.Bytes(), data[before.Offset:]) {
			t.Fatal("edit changed auxiliary image or failed")
		}
		icc := make([]byte, 132)
		binary.BigEndian.PutUint32(icc, 132)
		icc[8] = 4
		copy(icc[12:], "mntrGRAYXYZ ")
		copy(icc[36:], "acsp")
		out.Reset()
		if err := a.RewriteICC(t.Context(), bytes.NewReader(data), &out, icc); err != nil {
			t.Fatal(err)
		}
		m = read(out.Bytes())
		if m.Color == nil || !bytes.Equal(m.Color.ICCProfile, icc) || !bytes.HasSuffix(out.Bytes(), data[before.Offset:]) {
			t.Fatal("ICC assignment changed auxiliary image or failed")
		}
		for _, p := range []metadata.Privacy{metadata.RemovePersonalData, metadata.StripMetadata | metadata.KeepCopyright} {
			out.Reset()
			if err := a.Sanitize(t.Context(), bytes.NewReader(data), &out, p); err != nil {
				t.Fatal(err)
			}
			b := out.Bytes()
			g := read(b).HDR.GainMap
			if bytes.Contains(b, []byte("private")) || bytes.Contains(b, []byte("first")) || bytes.Contains(b, []byte("second")) {
				t.Fatal("private data survived cleanup")
			}
			if p == metadata.RemovePersonalData {
				if bytes.Count(b, []byte("untouched")) != 2 || !bytes.Contains(b, []byte(fmt.Sprintf("p:Length='%d'", before.Size))) || !bytes.Contains(b, []byte(fmt.Sprintf("i:Length = '%d'", g.Size))) {
					t.Fatal("unrelated XMP changed or stale length")
				}
			} else if bytes.Contains(b, []byte("untouched")) || bytes.Count(b, []byte("notice")) != 2 {
				t.Fatal("strip did not isolate rights")
			}
			for i, original := range [][]byte{data[:before.Offset-1], data[before.Offset:]} {
				next := [][]byte{b[:g.Offset-1], b[g.Offset:]}[i]
				at := bytes.Index(original, []byte{0xff, 0xda})
				if !bytes.HasSuffix(next, original[at:]) {
					t.Fatal("scan changed")
				}
			}
		}
	}
}

func TestUltraHDRRejectsConflictingMPF(t *testing.T) {
	for _, at := range []int{64, 80, 84} {
		data := hdrPair(t, binary.BigEndian)
		data[at+3]++
		var out bytes.Buffer
		err := (Adapter{}).Sanitize(t.Context(), bytes.NewReader(data), &out, metadata.RemoveComments)
		if !errors.Is(err, metadata.ErrUnsupported) || out.Len() != 0 {
			t.Fatalf("bad offset %d: error %v and %d bytes", at, err, out.Len())
		}
	}
}

func TestUltraHDRISOCleanup(t *testing.T) {
	base := []byte(ultrahdr.ISOHeader + "\x00\x00\x00\x00")
	params := append(bytes.Clone(base), 0x40)
	for _, n := range []int32{0, 2, -1, 2, 1, 0, 0} {
		params = binary.BigEndian.AppendUint32(params, uint32(n))
		params = binary.BigEndian.AppendUint32(params, 1)
	}
	part := sourceJPEG(t)
	pair := append(withSegments(part, segmentBytes(0xe2, base), segmentBytes(0xfe, []byte("private"))),
		withSegments(part, segmentBytes(0xe2, params), segmentBytes(0xfe, []byte("private")))...)
	clean := privacyJPEG(t, pair, metadata.StripMetadata)
	g, err := ultrahdr.Find(t.Context(), clean)
	if err != nil || g == nil || g.Standard != "ISO 21496-1" || !bytes.Contains(clean, params) || bytes.Contains(clean, []byte("private")) {
		t.Fatalf("gain %+v, error %v", g, err)
	}
}
