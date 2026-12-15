package jpegxl

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"testing"

	"github.com/andybalholm/brotli"
	codec "github.com/rabenauge/picsetgo/formats/jpegxl"
	"github.com/rabenauge/picsetgo/internal/gojxl/jxl"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
)

func rawFixture(t testing.TB) []byte {
	t.Helper()
	data, err := os.ReadFile("../../formats/jpegxl/testdata/rgba8.jxl")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte{0xff, 0x0a}) {
		t.Fatal("expected raw JPEG XL codestream")
	}
	return data
}

func setTitle(s string) metadata.Patch {
	return metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{s}}}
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

func testBox(kind string, data []byte) []byte {
	return append(append(binary.BigEndian.AppendUint32(nil, uint32(len(data)+8)), kind...), data...)
}

const testPreamble = "\x00\x00\x00\x0cJXL \x0d\x0a\x87\x0a\x00\x00\x00\x14ftypjxl \x00\x00\x00\x00jxl "

func TestWrapRawCodestream(t *testing.T) {
	src := rawFixture(t)
	m := read(t, src)
	if m.Format != "jpegxl" || m.Variant != "codestream" || m.Width != 51 || m.Height != 41 {
		t.Fatalf("unexpected metadata: %+v", m)
	}
	var reg metadata.Registry
	if err := reg.Register(Adapter{}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := reg.Update(t.Context(), "jpegxl", bytes.NewReader(src), &out, setTitle("Grüße")); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out.Bytes(), []byte(testPreamble)) || !bytes.HasSuffix(out.Bytes(), testBox("jxlc", src)) {
		t.Fatal("encoded image data changed")
	}
	m = read(t, out.Bytes())
	if m.Variant != "container" || !reflect.DeepEqual(m.Fields[metadata.Title], []string{"Grüße"}) {
		t.Fatalf("unexpected round trip: %+v", m)
	}
	oldImage, err := codec.Decode(bytes.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	newImage, err := codec.Decode(bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(oldImage, newImage) {
		t.Fatal("decoded pixels changed")
	}
	if actual := rewrite(t, Adapter{}, src, nil); !bytes.Equal(actual, src) {
		t.Fatal("empty patch changed a raw codestream")
	}
}

func TestFragmentsAndUnrelatedXML(t *testing.T) {
	src := rawFixture(t)
	first := testBox("jxlp", append([]byte{0, 0, 0, 0}, src[:1]...))
	last := append([]byte("\x00\x00\x00\x00jxlp\x80\x00\x00\x01"), src[1:]...)
	xml := testBox("xml ", []byte("<other vendor=\"test\"/>"))
	data := append([]byte(testPreamble), first...)
	data = append(data, xml...)
	data = append(data, last...)
	out := rewrite(t, Adapter{}, data, setTitle("fragmented"))
	if !bytes.Contains(out, first) || !bytes.Contains(out, xml) || !bytes.HasSuffix(out, last) {
		t.Fatal("codestream fragments or unrelated XML changed")
	}
	after := rewrite(t, Adapter{}, out, metadata.Patch{{Op: metadata.Remove, Field: metadata.Title}})
	if m := read(t, after); len(m.Fields) != 0 || !bytes.Contains(after, xml) {
		t.Fatalf("unexpected metadata after removal: %+v", m)
	}
}

func TestRefuseJPEGReconstruction(t *testing.T) {
	data := append([]byte(testPreamble), testBox("jbrd", []byte("reconstruction"))...)
	data = append(data, testBox("jxlc", rawFixture(t))...)
	if copy := rewrite(t, Adapter{}, data, nil); !bytes.Equal(copy, data) {
		t.Fatal("empty patch changed reconstruction")
	}
	var dst bytes.Buffer
	err := (Adapter{}).Rewrite(t.Context(), bytes.NewReader(data), &dst, setTitle("new"))
	if !errors.Is(err, metadata.ErrUnsupported) || dst.Len() != 0 {
		t.Fatalf("reconstruction rewrite: %v, %d output bytes", err, dst.Len())
	}
}

func TestTruncatedContainer(t *testing.T) {
	data := append([]byte(testPreamble), testBox("jxlc", rawFixture(t))...)
	if err := (Adapter{}).Rewrite(t.Context(), bytes.NewReader(data[:len(data)-1]), io.Discard, setTitle("x")); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated container: %v", err)
	}
}

func compressedBox(t *testing.T, kind string, payload []byte) []byte {
	t.Helper()
	var compressed bytes.Buffer
	compressed.WriteString(kind)
	writer := brotli.NewWriter(&compressed)
	if _, err := writer.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return testBox("brob", compressed.Bytes())
}

func TestCompressedMetadataAndEXIFHeader(t *testing.T) {
	exif, err := packet.RewriteEXIF(nil, metadata.Patch{
		{Op: metadata.Set, Field: metadata.Description, Values: []string{"EXIF description"}},
	}, maxMetadata)
	if err != nil {
		t.Fatal(err)
	}
	offsetEXIF := append([]byte("\x00\x00\x00\x06Exif\x00\x00"), exif...)
	otherEXIF := append(make([]byte, 4), exif...)
	const xmp = `<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns:dc="http://purl.org/dc/elements/1.1/"><rdf:Description dc:description="XMP description"/></rdf:RDF>`
	unrelated := compressedBox(t, "xml ", []byte("<other/>"))
	data := append([]byte(testPreamble), testBox("Exif", otherEXIF)...)
	data = append(data, compressedBox(t, "Exif", offsetEXIF)...)
	data = append(data, compressedBox(t, "xml ", []byte(xmp))...)
	data = append(data, unrelated...)
	data = append(data, testBox("jxlc", rawFixture(t))...)
	m := read(t, data)
	if len(m.Native) != 4 || m.Native[1].Standard != "EXIF" || m.Native[1].Source != "brob" ||
		!bytes.Equal(m.Native[1].Data, offsetEXIF) ||
		!reflect.DeepEqual(m.Fields[metadata.Description], []string{"XMP description"}) {
		t.Fatalf("unexpected metadata: %+v", m)
	}
	if s := m.SourcesFor(metadata.Description); len(s) != 3 || !s[0].Selected || s[0].Source != "brob" || len(m.Conflicts) != 1 {
		t.Fatal(s, m.Conflicts)
	}
	out := rewrite(t, Adapter{}, data, metadata.Patch{
		{Op: metadata.Set, Field: metadata.Description, Values: []string{"Updated"}},
	})
	m = read(t, out)
	if !reflect.DeepEqual(m.Fields[metadata.Description], []string{"Updated"}) ||
		!bytes.Contains(out, unrelated) || len(m.Warnings) != 0 {
		t.Fatalf("unexpected rewritten metadata: %+v", m)
	}
	for i, start := range []int{4, 10} {
		block := m.Native[i]
		if block.Source != "Exif" {
			t.Fatalf("changed packet was not written as Exif: %+v", block)
		}
		fields, err := packet.ParseEXIF(block.Data[start:], maxMetadata)
		if err != nil || !reflect.DeepEqual(fields[metadata.Description], []string{"Updated"}) {
			t.Fatalf("EXIF %d: %v, %v", i, fields, err)
		}
	}
	if !bytes.Equal(m.Native[1].Data[:10], offsetEXIF[:10]) {
		t.Fatal("EXIF box preamble changed")
	}
}

func TestOriginalICC(t *testing.T) {
	src, err := os.ReadFile("testdata/icc.jxl")
	if err != nil {
		t.Fatal(err)
	}
	first := testBox("jxlp", append([]byte{0, 0, 0, 0}, src[:24]...))
	last := testBox("jxlp", append([]byte{0x80, 0, 0, 1}, src[24:]...))
	boxed := append(append([]byte(testPreamble), first...), last...)
	for _, data := range [][]byte{src, boxed} {
		before := read(t, data)
		if before.Width != 4 || before.Height != 3 || len(before.Native) != 1 || before.Native[0].Standard != "ICC" {
			t.Fatalf("unexpected ICC metadata: %+v", before)
		}
		const want = "6f6fe5cc53cd24ceeb7997fb24ce2889fdfb88d88ce4fdc5f8e25e0481294953"
		if got := fmt.Sprintf("%x", sha256.Sum256(before.Native[0].Data)); got != want {
			t.Fatalf("original ICC checksum %s, want %s", got, want)
		}
		after := read(t, rewrite(t, Adapter{}, data, setTitle("Retains ICC")))
		if !reflect.DeepEqual(before.Native[0], after.Native[0]) {
			t.Fatal("original ICC profile changed")
		}
	}
}

func TestNewEXIFAndOpaqueXML(t *testing.T) {
	src := rawFixture(t)
	exif := rewrite(t, Adapter{NewFieldStandard: "EXIF"}, src, metadata.Patch{
		{Op: metadata.Set, Field: metadata.Authors, Values: []string{"Author"}},
	})
	m := read(t, exif)
	if len(m.Native) != 1 || m.Native[0].Standard != "EXIF" ||
		!reflect.DeepEqual(m.Fields[metadata.Authors], []string{"Author"}) {
		t.Fatalf("unexpected native EXIF: %+v", m)
	}
	xml := []byte("<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><vendor>caf\xe9</vendor>")
	data := append([]byte(testPreamble), testBox("xml ", xml)...)
	data = append(data, testBox("jxlc", src)...)
	m = read(t, data)
	if len(m.Native) != 1 || m.Native[0].Standard != "XML" || !bytes.Equal(m.Native[0].Data, xml) {
		t.Fatalf("opaque XML was not preserved: %+v", m)
	}
	if copy := rewrite(t, Adapter{}, data, nil); !bytes.Equal(copy, data) {
		t.Fatal("empty patch changed opaque XML")
	}
	var dst bytes.Buffer
	err := (Adapter{}).Rewrite(t.Context(), bytes.NewReader(data), &dst, setTitle("new"))
	if !errors.Is(err, metadata.ErrUnsupported) || dst.Len() != 0 {
		t.Fatalf("opaque XML rewrite: %v, %d output bytes", err, dst.Len())
	}
}

func FuzzReadAndRewrite(f *testing.F) {
	raw := rawFixture(f)
	f.Add(raw)
	f.Add(append([]byte(testPreamble), testBox("jxlc", raw)...))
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

func TestPrivacyBoxes(t *testing.T) {
	raw := rawFixture(t)
	data := rewrite(t, Adapter{}, raw, metadata.Patch{{Op: metadata.Set, Field: metadata.Authors, Values: []string{"private"}}})
	var out bytes.Buffer
	if err := (Adapter{}).Sanitize(t.Context(), bytes.NewReader(data), &out, metadata.StripMetadata); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out.Bytes(), []byte("private")) || !bytes.Contains(out.Bytes(), raw) {
		t.Fatal("JXL privacy")
	}
	read(t, out.Bytes())
}

func TestHDRHeader(t *testing.T) {
	h := &jxl.ImageHeader{
		Colour:      jxl.ColourEncoding{WhitePoint: jxl.WPD65, Primaries: jxl.Prim2100, TransferFunction: jxl.TFPQ},
		BitDepth:    jxl.BitDepth{Float: true, BitsPerSample: 16, ExpBits: 5},
		ToneMapping: jxl.ToneMapping{IntensityTarget: 1000, LinearBelow: .5, RelativeToMaxDisplay: true},
	}
	info := headerMetadata(h)
	m := info.WithDetails()
	if m.HDR == nil || m.HDR.IsHDR == nil || !*m.HDR.IsHDR || m.HDR.SampleType != metadata.SampleHalfFloat || m.HDR.ToneMapping != "" {
		t.Fatal(m.HDR)
	}
	tm := m.HDR.ToneMappingParameters
	if tm == nil || tm.IntensityTarget != 1000 || tm.LinearBelow != .5 || !tm.RelativeToMaxDisplay {
		t.Fatal(tm)
	}
	h.ExtraChannels = []jxl.ExtraChannelInfo{{BitDepth: jxl.BitDepth{BitsPerSample: 8}}}
	info = headerMetadata(h)
	if info.HDR.SampleType != metadata.SampleMixed {
		t.Fatal(info.HDR)
	}
}
