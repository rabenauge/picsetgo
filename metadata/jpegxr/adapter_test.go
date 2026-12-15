package jpegxr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"reflect"
	"slices"
	"testing"

	codec "github.com/rabenauge/picsetgo/formats/jpegxr"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
)

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("../../formats/jpegxr/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func read(t *testing.T, a Adapter, data []byte) *metadata.Metadata {
	t.Helper()
	m, err := a.Read(t.Context(), bytes.NewReader(data))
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

func title(value string) metadata.Patch {
	return metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{value}}}
}

func fieldEntry(t *testing.T, data []byte, dir int, tag uint16) []byte {
	t.Helper()
	n := int(binary.LittleEndian.Uint16(data[dir:]))
	for i := range n {
		entry := data[dir+2+12*i:][:12]
		if binary.LittleEndian.Uint16(entry) == tag {
			return entry
		}
	}
	t.Fatalf("entry %#x absent", tag)
	return nil
}

func TestRegistryRewrite(t *testing.T) {
	for _, name := range []string{"gray-spatial.wdp", "rgba-planar.jxr", "rgb-spatial.hdp"} {
		t.Run(name, func(t *testing.T) {
			data := fixture(t, name)
			a := Adapter{}
			var registry metadata.Registry
			if err := registry.Register(a); err != nil {
				t.Fatal(err)
			}
			original := read(t, a, data)
			if original.Format != "jpegxr" || original.Width == 0 || original.Height == 0 || original.PageCount != 1 {
				t.Fatalf("unexpected metadata: %+v", original)
			}
			var dst bytes.Buffer
			if err := registry.Update(t.Context(), "jpegxr", bytes.NewReader(data), &dst, title("Grüße")); err != nil {
				t.Fatal(err)
			}
			out := dst.Bytes()
			if !bytes.Equal(out[8:len(data)], data[8:]) {
				t.Fatal("original JPEG XR payload bytes changed")
			}
			m := read(t, a, out)
			if !reflect.DeepEqual(m.Fields[metadata.Title], []string{"Grüße"}) ||
				m.Width != original.Width || m.Height != original.Height {
				t.Fatalf("unexpected rewritten metadata: %+v", m)
			}
			oldImage, err := codec.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			newImage, err := codec.Decode(bytes.NewReader(out))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(oldImage, newImage) {
				t.Fatal("decoded pixels changed")
			}
			if _, err := codec.DecodeConfig(struct{ io.Reader }{bytes.NewReader(out)}); err != nil {
				t.Fatalf("forward-only config: %v", err)
			}
			removed := rewrite(t, a, out, metadata.Patch{{Op: metadata.Remove, Field: metadata.Title}})
			if m := read(t, a, removed); len(m.Fields[metadata.Title]) != 0 {
				t.Fatalf("title survived removal: %+v", m.Fields)
			}
			if noop := rewrite(t, a, removed, nil); !bytes.Equal(noop, removed) {
				t.Fatal("empty patch changed the file")
			}
		})
	}
}

func TestPageSelectionAndEOFLength(t *testing.T) {
	data := fixture(t, "gray-spatial.wdp")
	dir := int(binary.LittleEndian.Uint32(data[4:]))
	count := int(binary.LittleEndian.Uint16(data[dir:]))
	size := 2 + count*12 + 4
	second := len(data) + len(data)%2
	data = append(data, make([]byte, second-len(data))...)
	data = append(data, bytes.Clone(data[dir:dir+size])...)
	binary.LittleEndian.PutUint32(data[dir+size-4:], uint32(second))
	length := fieldEntry(t, data, second, 0xbcc1)
	// The EOF-based primary stream cannot include the second IFD, so put the
	// second image's copy of the codestream at the original end of this input.
	primary := fieldEntry(t, data, second, 0xbcc0)
	off := int(binary.LittleEndian.Uint32(primary[8:]))
	n := int(binary.LittleEndian.Uint32(length[8:]))
	binary.LittleEndian.PutUint32(primary[8:], uint32(len(data)))
	binary.LittleEndian.PutUint32(length[8:], 0)
	data = append(data, bytes.Clone(data[off:off+n])...)
	a := Adapter{Page: 1, NewFieldStandard: "JXR"}
	out := rewrite(t, a, data, title("Zweite Seite"))
	m := read(t, a, out)
	if m.PageCount != 2 || m.PageIndex == nil || *m.PageIndex != 1 ||
		!reflect.DeepEqual(m.Fields[metadata.Title], []string{"Zweite Seite"}) {
		t.Fatalf("unexpected second page: %+v", m)
	}
	first := read(t, Adapter{}, out)
	if len(first.Fields[metadata.Title]) != 0 {
		t.Fatalf("first page changed: %+v", first.Fields)
	}
	firstIFD := int(binary.LittleEndian.Uint32(out[4:]))
	secondIFD := int(binary.LittleEndian.Uint32(out[firstIFD+size-4:]))
	if entry := fieldEntry(t, out, secondIFD, 0xbcc1); int(binary.LittleEndian.Uint32(entry[8:])) != n {
		t.Fatal("EOF-based extent grew after write")
	}
	if !bytes.Equal(out[8:len(data)], data[8:]) {
		t.Fatal("original pages or image bytes changed")
	}
}

func TestInvalidDirectory(t *testing.T) {
	data := fixture(t, "gray-spatial.wdp")
	dir := int(binary.LittleEndian.Uint32(data[4:]))
	count := int(binary.LittleEndian.Uint16(data[dir:]))
	binary.LittleEndian.PutUint32(data[dir+2+count*12:], uint32(dir))
	var dst bytes.Buffer
	if err := (Adapter{}).Rewrite(t.Context(), bytes.NewReader(data), &dst, title("x")); err == nil || dst.Len() != 0 {
		t.Fatalf("cyclic directory: %v, %d output bytes", err, dst.Len())
	}
	if _, err := (Adapter{}).Read(t.Context(), bytes.NewReader([]byte("not JPEG XR"))); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatalf("wrong signature: %v", err)
	}
}

func TestNativeAndXMPWithUnchangedPackets(t *testing.T) {
	a := Adapter{NewFieldStandard: "JXR"}
	src := rewrite(t, a, fixture(t, "gray-spatial.wdp"), title("Native title"))
	start := int(le.Uint32(src[4:]))
	count := int(le.Uint16(src[start:]))
	var rows [][]byte
	for n := range count {
		rows = append(rows, bytes.Clone(src[start+2+12*n:][:12]))
	}
	appendEntry := func(tag, kind uint16, count, value uint32) {
		row := le.AppendUint16(nil, tag)
		row = le.AppendUint16(row, kind)
		row = le.AppendUint32(row, count)
		rows = append(rows, le.AppendUint32(row, value))
	}
	appendPayload := func(data []byte) uint32 {
		if len(src)%2 != 0 {
			src = append(src, 0)
		}
		offset := uint32(len(src))
		src = append(src, data...)
		return offset
	}
	xmp, err := packet.RewriteXMP(nil, title("XMP title"), maxMetadata)
	if err != nil {
		t.Fatal(err)
	}
	appendEntry(tagXMP, 1, uint32(len(xmp)), appendPayload(xmp))
	icc := []byte("opaque ICC profile")
	appendEntry(tagICC, 7, uint32(len(icc)), appendPayload(icc))
	interop := []byte{1, 0, 1, 0, 2, 0, 4, 0, 0, 0, 'R', '9', '8', 0}
	date := []byte("2022:03:04 05:06:07\x00")
	exif := []byte{3, 0, 0x03, 0x90, 2, 0, 20, 0, 0, 0}
	exif = le.AppendUint32(exif, appendPayload(date))
	comment := []byte("ASCII\x00\x00\x00private-comment")
	exif = append(exif, 0x86, 0x92, 7, 0)
	exif = le.AppendUint32(exif, uint32(len(comment)))
	exif = le.AppendUint32(exif, appendPayload(comment))
	exif = append(exif, 0x05, 0xa0, 4, 0, 1, 0, 0, 0)
	exif = le.AppendUint32(exif, appendPayload(interop))
	appendEntry(tagEXIF, 4, 1, appendPayload(exif))
	private := []byte("unrecognized payload")
	privateOff := appendPayload(private)
	appendEntry(0xcafe, 7, uint32(len(private)), privateOff)
	slices.SortFunc(rows, func(a, b []byte) int { return int(le.Uint16(a)) - int(le.Uint16(b)) })
	dir := le.AppendUint16(nil, uint16(len(rows)))
	for _, row := range rows {
		dir = append(dir, row...)
	}
	newIFD := appendPayload(le.AppendUint32(dir, 0))
	le.PutUint32(src[4:], newIFD)

	m := read(t, a, src)
	if !reflect.DeepEqual(m.Fields[metadata.Title], []string{"XMP title"}) || len(m.Warnings) != 1 {
		t.Fatalf("unexpected conflicts: %+v", m)
	}
	if s := m.SourcesFor(metadata.Title); len(s) != 2 || !s[0].Selected || s[1].Source != "IFD" ||
		!slices.Equal(m.Conflicts, []metadata.Field{metadata.Title}) {
		t.Fatal(s, m.Conflicts)
	}
	out := rewrite(t, a, src, title("Zusammengeführt"))
	m = read(t, a, out)
	if !reflect.DeepEqual(m.Fields[metadata.Title], []string{"Zusammengeführt"}) || len(m.Warnings) != 0 {
		t.Fatalf("unexpected edit: %+v", m)
	}
	for name, want := range map[string][]byte{
		"ICC": icc, "ExifIFD": exif, "ExifIFD tag 0x9003": date, "InteropIFD": interop,
		"DocumentName": []byte("Zusammengeführt\x00"),
	} {
		found := false
		for _, raw := range m.Native {
			found = found || (raw.Name == name && bytes.Equal(raw.Data, want))
		}
		if !found {
			t.Fatalf("missing original or updated %s field", name)
		}
	}
	if m.Camera == nil || m.Camera.DateTimeOriginal != "2022:03:04 05:06:07" {
		t.Fatal("missing native EXIF date")
	}
	updated := rewrite(t, a, out, metadata.Patch{{Field: metadata.DateTimeOriginal, Op: metadata.Set, Values: []string{"2024:02:03 12:00:00"}}})
	if read(t, a, updated).Camera.DateTimeOriginal != "2024:02:03 12:00:00" || bytes.Contains(updated, []byte("DateTimeOriginal")) {
		t.Fatal("native date was not updated")
	}
	if !slices.Equal(m.Fields[metadata.Comments], []string{"private-comment"}) {
		t.Fatal(m.Fields)
	}
	edited := rewrite(t, a, out, metadata.Patch{{Field: metadata.Comments, Op: metadata.Set, Values: []string{"latest-comment"}}})
	if !slices.Equal(read(t, a, edited).Fields[metadata.Comments], []string{"latest-comment"}) {
		t.Fatal("comment edit")
	}
	// A kept date and a discarded comment must not share storage.
	aliased := bytes.Clone(edited)
	pointer := fieldEntry(t, aliased, int(le.Uint32(aliased[4:])), tagEXIF)
	child := int(le.Uint32(pointer[8:]))
	dateTag := fieldEntry(t, aliased, child, 0x9003)
	commentTag := fieldEntry(t, aliased, child, 0x9286)
	copy(commentTag[8:], dateTag[8:])
	var clean bytes.Buffer
	if err := a.Sanitize(t.Context(), bytes.NewReader(aliased), &clean, metadata.RemoveComments); !errors.Is(err, metadata.ErrUnsupported) || clean.Len() != 0 {
		t.Fatal("accepted shared comment data", err)
	}
	if err := a.Sanitize(t.Context(), bytes.NewReader(edited), &clean, metadata.RemoveComments); err != nil {
		t.Fatal(err)
	}
	safe := read(t, a, clean.Bytes())
	if bytes.Contains(clean.Bytes(), []byte("-comment")) || len(safe.Fields[metadata.Comments]) != 0 || safe.Camera == nil || safe.Camera.DateTimeOriginal != m.Camera.DateTimeOriginal || !bytes.Contains(clean.Bytes(), interop) {
		t.Fatal("incorrect selective cleanup", safe.Fields)
	}
	after := int(le.Uint32(out[4:]))
	if e := fieldEntry(t, out, after, 0xcafe); le.Uint32(e[8:]) != privateOff ||
		!bytes.Equal(out[privateOff:privateOff+uint32(len(private))], private) {
		t.Fatal("private entry changed")
	}
	if alternate := rewrite(t, a, src, title("Zusammengeführt")); !bytes.Equal(alternate, out) {
		t.Fatal("identical inputs produced different output")
	}
}

func TestForwardConfigWithDistantGUID(t *testing.T) {
	data := fixture(t, "gray16.jxr")
	firstIFD := int(le.Uint32(data[4:]))
	entry := fieldEntry(t, data, firstIFD, 0xbc01)
	off := le.Uint32(entry[8:])
	guid := bytes.Clone(data[off : off+16])
	data = append(data, make([]byte, (1<<20)+2-len(data))...)
	le.PutUint32(fieldEntry(t, data, firstIFD, 0xbc01)[8:], uint32(len(data)))
	data = append(data, guid...)
	if _, err := codec.DecodeConfig(struct{ io.Reader }{bytes.NewReader(data)}); err != nil {
		t.Fatalf("input forward-only config: %v", err)
	}
	out := rewrite(t, Adapter{}, data, title("Distant IFD"))
	if _, err := codec.DecodeConfig(struct{ io.Reader }{bytes.NewReader(out)}); err != nil {
		t.Fatalf("output forward-only config: %v", err)
	}
}

func TestNativeAuthorListLimits(t *testing.T) {
	a := Adapter{NewFieldStandard: "JXR"}
	src := fixture(t, "gray-spatial.wdp")
	authors := make([]string, maxChanges)
	for i := 1; i < len(authors); i++ {
		authors[i] = "Ada"
	}
	data := rewrite(t, a, src, metadata.Patch{{Op: metadata.Set, Field: metadata.Authors, Values: authors}})
	m := read(t, a, data)
	if !reflect.DeepEqual(m.Fields[metadata.Authors], authors) {
		t.Fatal("native author list did not round trip")
	}
	var out bytes.Buffer
	err := a.Rewrite(t.Context(), bytes.NewReader(data), &out, metadata.Patch{
		{Op: metadata.Add, Field: metadata.Authors, Values: []string{"Another"}},
	})
	if !errors.Is(err, metadata.ErrInvalidPatch) || out.Len() != 0 {
		t.Fatalf("oversized author list: %v, %d output bytes", err, out.Len())
	}
}

func FuzzReadAndRewrite(f *testing.F) {
	f.Add(fixture(f, "gray-spatial.wdp"))
	f.Add(fixture(f, "rgba-planar.jxr"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<20 {
			t.Skip()
		}
		a := Adapter{}
		if _, err := a.Read(t.Context(), bytes.NewReader(data)); err != nil {
			return
		}
		var dst bytes.Buffer
		if err := a.Rewrite(t.Context(), bytes.NewReader(data), &dst, title("Updated")); err != nil {
			if dst.Len() != 0 {
				t.Fatalf("rewrite produced output before returning %v", err)
			}
			return
		}
		if m := read(t, a, dst.Bytes()); !reflect.DeepEqual(m.Fields[metadata.Title], []string{"Updated"}) {
			t.Fatalf("edited title did not round trip: %+v", m.Fields)
		}
	})
}

func TestPrivacyClearsOldIFDs(t *testing.T) {
	for _, name := range []string{"gray-spatial.wdp", "rgba-planar.jxr"} {
		base := fixture(t, name)
		data := rewrite(t, Adapter{NewFieldStandard: "JXR"}, base, metadata.Patch{{Op: metadata.Set, Field: metadata.Authors, Values: []string{"private-native"}}})
		data = rewrite(t, Adapter{}, data, title("private-title"))
		var out bytes.Buffer
		if err := (Adapter{}).Sanitize(t.Context(), bytes.NewReader(data), &out, metadata.StripMetadata); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(out.Bytes(), []byte("private")) {
			t.Fatal("unreferenced data survived")
		}
		read(t, Adapter{}, out.Bytes())
		d, err := parseDocument(t.Context(), base)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range []span{d.pages[0].image, d.pages[0].alpha} {
			if !bytes.Equal(base[s.start:s.end], out.Bytes()[s.start:s.end]) {
				t.Fatal("codestream changed")
			}
		}
	}
}
