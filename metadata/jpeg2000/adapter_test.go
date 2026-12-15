package jpeg2000

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"reflect"
	"testing"

	codec "github.com/rabenauge/picsetgo/formats/jpeg2000"
	jp2 "github.com/rabenauge/picsetgo/internal/jpeg2000"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
)

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("../../testimgs/jpeg2000/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func read(t *testing.T, data []byte) *metadata.Metadata {
	t.Helper()
	m, err := (Adapter{}).Read(t.Context(), bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func rewrite(t *testing.T, a Adapter, data []byte, patch metadata.Patch) []byte {
	t.Helper()
	var dst bytes.Buffer
	if err := a.Rewrite(t.Context(), bytes.NewReader(data), &dst, patch); err != nil {
		t.Fatal(err)
	}
	return dst.Bytes()
}

func setTitle(s string) metadata.Patch {
	return metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{s}}}
}

func testBox(kind string, body []byte) []byte {
	return append(append(binary.BigEndian.AppendUint32(nil, uint32(8+len(body))), kind...), body...)
}

func mediaBox(t *testing.T, data []byte) []byte {
	t.Helper()
	for len(data) > 0 {
		kind, _, tail, err := jp2.ReadBox(data)
		if err != nil {
			t.Fatal(err)
		}
		if kind == "jp2c" {
			return data[:len(data)-len(tail)]
		}
		data = tail
	}
	t.Fatal("missing jp2c box")
	return nil
}

func TestJP2RegistryRoundTrip(t *testing.T) {
	original := fixture(t, "rgba.jp2")
	start := read(t, original)
	if start.Format != "jp2" || start.Width != 16 || start.Height != 8 {
		t.Fatalf("unexpected JP2 header: %+v", start)
	}
	var reg metadata.Registry
	for _, a := range []metadata.CapabilityProvider{Adapter{}, CodestreamAdapter{}} {
		if err := reg.Register(a); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := reg.Update(t.Context(), "jp2", bytes.NewReader(original), &out, setTitle("Grüße")); err != nil {
		t.Fatal(err)
	}
	m, err := reg.Read(t.Context(), "jp2", bytes.NewReader(out.Bytes()))
	if err != nil || !reflect.DeepEqual(m.Fields[metadata.Title], []string{"Grüße"}) {
		t.Fatalf("edited metadata: %+v, %v", m, err)
	}
	if !bytes.Equal(mediaBox(t, original), mediaBox(t, out.Bytes())) {
		t.Fatal("encoded image data changed")
	}
	before, err := codec.Decode(bytes.NewReader(original))
	if err != nil {
		t.Fatal(err)
	}
	after, err := codec.Decode(bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatal("decoded pixels changed")
	}
	withoutTitle := rewrite(t, Adapter{}, out.Bytes(), metadata.Patch{{Op: metadata.Remove, Field: metadata.Title}})
	if m := read(t, withoutTitle); len(m.Fields[metadata.Title]) != 0 {
		t.Fatalf("title survived removal: %+v", m)
	}
}

func TestRawCodestream(t *testing.T) {
	data := fixture(t, "gray16.j2k")
	m, err := (CodestreamAdapter{}).Read(t.Context(), bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if m.Format != "j2k" || m.Width != 8 || m.Height != 4 ||
		!bytes.Contains(m.DecoderFields, []byte(`"bitsPerComponent":[16]`)) {
		t.Fatalf("unexpected J2K metadata: %+v", m)
	}
	if _, err := (Adapter{}).Read(t.Context(), bytes.NewReader(data)); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatalf("wrong format: %v", err)
	}
}

func TestUnknownBoxesAndEOFData(t *testing.T) {
	src := fixture(t, "rgba.jp2")
	media := mediaBox(t, src)
	prefix := src[:len(src)-len(media)]
	vendor := testBox("uuid", []byte("unknown-uuid-123vendor data"))
	xml := testBox("xml ", []byte("<vendor/>"))
	stream := bytes.Clone(media)
	binary.BigEndian.PutUint32(stream, 0)
	data := append(bytes.Clone(prefix), vendor...)
	data = append(data, xml...)
	data = append(data, stream...)
	out := rewrite(t, Adapter{}, data, setTitle("EOF"))
	if !bytes.HasPrefix(out, data[:len(data)-len(stream)]) || !bytes.HasSuffix(out, stream) {
		t.Fatal("unknown metadata or EOF codestream changed")
	}
	if m := read(t, out); len(m.Native) != 3 {
		t.Fatalf("unexpected native packets: %+v", m.Native)
	}
}

func TestMalformedBoxDoesNotWrite(t *testing.T) {
	src := fixture(t, "rgba.jp2")
	var out bytes.Buffer
	if err := (Adapter{}).Rewrite(t.Context(), bytes.NewReader(src[:len(src)-1]), &out, setTitle("x")); err == nil || out.Len() != 0 {
		t.Fatalf("truncated file: %v, %d output bytes", err, out.Len())
	}
	if _, err := (CodestreamAdapter{}).Read(t.Context(), bytes.NewReader([]byte(jp2.J2KSignature))); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated SIZ marker: %v", err)
	}
}

func TestUUIDPacketsAndExtendedSize(t *testing.T) {
	src := fixture(t, "rgba.jp2")
	setDescription := func(value string) metadata.Patch {
		return metadata.Patch{{Op: metadata.Set, Field: metadata.Description, Values: []string{value}}}
	}
	withEXIF := rewrite(t, Adapter{NewFieldStandard: "EXIF"}, src, setDescription("EXIF text"))
	exif := read(t, withEXIF).Native
	if len(exif) != 1 || exif[0].Standard != "EXIF" || !bytes.Contains(withEXIF, []byte(exifUUID)) {
		t.Fatalf("unexpected EXIF: %+v", exif)
	}
	withPrefix := append([]byte(adobeEXIFUUID+exifPrefix), exif[0].Data...)
	extended := be.AppendUint64([]byte("\x00\x00\x00\x01uuid"), uint64(16+len(withPrefix)))
	extended = append(extended, withPrefix...)
	xmp, err := packet.RewriteXMP(nil, setDescription("XMP text"), maxMetadata)
	if err != nil {
		t.Fatal(err)
	}
	data := append(bytes.Clone(withEXIF), extended...)
	data = append(data, testBox("uuid", append([]byte(xmpUUID), xmp...))...)
	data = append(data, testBox("uuid", []byte(iptcUUID+"original IPTC"))...)
	if m := read(t, data); !reflect.DeepEqual(m.Fields[metadata.Description], []string{"XMP text"}) ||
		len(m.Native) != 4 || len(m.Warnings) != 1 {
		t.Fatalf("unexpected source metadata: %+v", m)
	}
	if m := read(t, data); len(m.SourcesFor(metadata.Description)) != 3 || len(m.Conflicts) != 1 {
		t.Fatal(m.FieldSources, m.Conflicts)
	}
	out := rewrite(t, Adapter{}, data, setDescription("Synchronized"))
	m := read(t, out)
	if !reflect.DeepEqual(m.Fields[metadata.Description], []string{"Synchronized"}) ||
		len(m.Native) != 4 || len(m.Warnings) != 0 || !bytes.Equal(m.Native[3].Data, []byte("original IPTC")) {
		t.Fatalf("unexpected edited metadata: %+v", m)
	}
	for i, b := range m.Native[:2] {
		payload := bytes.TrimPrefix(b.Data, []byte(exifPrefix))
		fields, err := packet.ParseEXIF(payload, maxMetadata)
		if err != nil || !reflect.DeepEqual(fields[metadata.Description], []string{"Synchronized"}) {
			t.Fatalf("EXIF packet %d: %v, %v", i, fields, err)
		}
	}
	if !bytes.HasPrefix(m.Native[1].Data, []byte(exifPrefix)) {
		t.Fatal("EXIF prefix changed")
	}
}

func TestICCAndSecondCodestream(t *testing.T) {
	src := fixture(t, "rgba.jp2")
	dst := make([]byte, 0, len(src))
	profile := bytes.Repeat([]byte{0x5a}, 256)
	for len(src) > 0 {
		kind, payload, tail, err := jp2.ReadBox(src)
		if err != nil {
			t.Fatal(err)
		}
		if kind == "jp2h" {
			colr := testBox("colr", append([]byte{2, 0, 0}, profile...))
			dst = append(dst, testBox("jp2h", append(bytes.Clone(payload), colr...))...)
		} else {
			dst = append(dst, src[:len(src)-len(tail)]...)
		}
		src = tail
	}
	second := testBox("jp2c", fixture(t, "gray16.j2k"))
	dst = append(dst, second...)
	out := rewrite(t, Adapter{}, dst, setTitle("Keeps ICC"))
	if !bytes.Equal(mediaBox(t, dst), mediaBox(t, out)) || !bytes.HasSuffix(out, second) {
		t.Fatal("JP2 codestream boxes changed")
	}
	m := read(t, out)
	if m.Width != 16 || m.Height != 8 || len(m.Native) != 2 || m.Native[0].Standard != "ICC" ||
		!bytes.Equal(m.Native[0].Data, profile) {
		t.Fatalf("unexpected ICC metadata: %+v", m)
	}
}

func TestIndexAndSecurityRefusal(t *testing.T) {
	for _, kind := range []string{"iptr", "meta"} {
		t.Run(kind, func(t *testing.T) {
			data := append(fixture(t, "rgba.jp2"), testBox(kind, make([]byte, 16))...)
			out := rewrite(t, Adapter{}, data, nil)
			if !bytes.Equal(out, data) {
				t.Fatal("empty patch changed a file with protected layout")
			}
			var dst bytes.Buffer
			err := (Adapter{}).Rewrite(t.Context(), bytes.NewReader(data), &dst, setTitle("x"))
			if !errors.Is(err, metadata.ErrUnsupported) || dst.Len() != 0 {
				t.Fatalf("protected layout: %v, %d output bytes", err, dst.Len())
			}
		})
	}
}

func FuzzReadAndRewrite(f *testing.F) {
	f.Add(fixture(f, "rgba.jp2"))
	f.Add(fixture(f, "gray16.j2k"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<20 {
			t.Skip()
		}
		a := Adapter{}
		if _, err := a.Read(t.Context(), bytes.NewReader(data)); err != nil {
			return
		}
		var dst bytes.Buffer
		if err := a.Rewrite(t.Context(), bytes.NewReader(data), &dst, setTitle("Updated")); err != nil {
			if dst.Len() != 0 {
				t.Fatalf("rewrite produced output before returning %v", err)
			}
			return
		}
		if m := read(t, dst.Bytes()); !reflect.DeepEqual(m.Fields[metadata.Title], []string{"Updated"}) {
			t.Fatalf("edited title did not round trip: %+v", m.Fields)
		}
	})
}

func TestInvalidImageHeaders(t *testing.T) {
	j2k := fixture(t, "gray16.j2k")
	j2k[42] = 38 // Ssiz stores the precision minus one.
	if _, err := (CodestreamAdapter{}).Read(t.Context(), bytes.NewReader(j2k)); err == nil {
		t.Fatal("accepted out-of-range component precision")
	}
	jp2File := fixture(t, "rgba.jp2")
	kind := bytes.Index(jp2File, []byte("cdef"))
	be.PutUint32(jp2File[kind-4:kind], 0)
	if _, err := (Adapter{}).Read(t.Context(), bytes.NewReader(jp2File)); err == nil {
		t.Fatal("accepted an EOF-sized JP2 header child")
	}
}

func TestPrivacyBoxes(t *testing.T) {
	raw := fixture(t, "rgba.jp2")
	data := rewrite(t, Adapter{}, raw, metadata.Patch{{Op: metadata.Set, Field: metadata.Authors, Values: []string{"private"}}})
	var out bytes.Buffer
	if err := (Adapter{}).Sanitize(t.Context(), bytes.NewReader(data), &out, metadata.RemovePersonalData); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out.Bytes(), []byte("private")) || !bytes.Equal(mediaBox(t, raw), mediaBox(t, out.Bytes())) {
		t.Fatal("JP2 privacy")
	}
	read(t, out.Bytes())
}
