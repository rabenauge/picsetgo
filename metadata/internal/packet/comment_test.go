package packet

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func commentEdit(s string) metadata.Patch {
	return metadata.Patch{{Field: metadata.Comments, Op: metadata.Set, Values: []string{s}}}
}

// Build IFD0 and its ExifIFD independently of the writer.
func commentTIFF(order binary.ByteOrder, raw string) []byte {
	b := make([]byte, 44)
	copy(b, "II")
	if order == binary.BigEndian {
		copy(b, "MM")
	}
	order.PutUint16(b[2:], 42)
	order.PutUint32(b[4:], 8)
	for _, offset := range []int{8, 26} {
		order.PutUint16(b[offset:], 1)
	}
	order.PutUint16(b[10:], 0x8769)
	order.PutUint16(b[12:], 4)
	order.PutUint32(b[14:], 1)
	order.PutUint32(b[18:], 26)
	order.PutUint16(b[28:], 0x9286)
	order.PutUint16(b[30:], 7)
	order.PutUint32(b[32:], uint32(len(raw)))
	order.PutUint32(b[36:], 44)
	return append(b, raw...)
}

func TestUserCommentWireEncodings(t *testing.T) {
	for _, tc := range []struct {
		order     binary.ByteOrder
		raw, want string
	}{
		{binary.LittleEndian, "ASCII\x00\x00\x00hello\x00\x00", "hello"},
		{binary.BigEndian, "ASCII\x00\x00\x00", ""},
		{binary.LittleEndian, "UNICODE\x00\xfc\x00\x00\x00", "ü"},
		{binary.BigEndian, "UNICODE\x00\x00\xfc", "ü"},
		{binary.LittleEndian, "UNICODE\x00\xfe\xff\xd8\x3d\xde\x00", "😀"},
		{binary.BigEndian, "UNICODE\x00\xff\xfe\xfc\x00", "ü"},
		{binary.BigEndian, "JIS\x00\x00\x00\x00\x00\x46\x7c\x4b\x5c", "日本"},
		{binary.BigEndian, "JIS\x00\x00\x00\x00\x00\x1b$BF|K\\\x1b(B", "日本"},
	} {
		b := commentTIFF(tc.order, tc.raw)
		fields, err := ParseEXIF(b, len(b))
		if err != nil || !slices.Equal(fields[metadata.Comments], []string{tc.want}) {
			t.Errorf("%x got %v %v", tc.raw, fields, err)
			continue
		}
		same, err := RewriteEXIF(b, commentEdit(tc.want), len(b))
		if err != nil || !bytes.Equal(b, same) {
			t.Fatal("no-op changed wire bytes", err)
		}
	}
}

func TestUserCommentRoundTrip(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.BigEndian, binary.LittleEndian} {
		src := commentTIFF(order, "ASCII\x00\x00\x00old")
		for _, s := range []string{"ascii", "", "Küste 🦊\n日本", "\ufeffinitial"} {
			out, err := RewriteEXIF(src, commentEdit(s), 2048)
			if err != nil {
				t.Fatal(err)
			}
			fields, err := ParseEXIF(out, len(out))
			if err != nil || !slices.Equal(fields[metadata.Comments], []string{s}) {
				t.Fatal(s, fields, err)
			}
			root := order.Uint32(out[4:])
			child := order.Uint32(out[root+10:])
			tag := out[child+2:]
			if order.Uint16(tag) != 0x9286 || order.Uint16(tag[2:]) != 7 {
				t.Fatalf("wrong tag %x", tag[:12])
			}
			payload := out[order.Uint32(tag[8:]):]
			if IsASCII([]byte(s)) {
				if !bytes.HasPrefix(payload, []byte("ASCII\x00\x00\x00"+s)) {
					t.Fatal("wrong ASCII payload")
				}
			} else if string(payload[:8]) != "UNICODE\x00" || order.Uint16(payload[8:]) != 0xfeff {
				t.Fatal("missing Unicode prefix or BOM")
			}
			clean, err := RewriteEXIF(out, metadata.Patch{{Op: metadata.Remove, Field: metadata.Comments}}, 2048)
			if err != nil {
				t.Fatal(err)
			}
			f, err := ParseEXIF(clean, len(clean))
			if _, ok := f[metadata.Comments]; ok || err != nil {
				t.Fatal(f, err)
			}
		}
	}
	if _, err := RewriteEXIF(nil, commentEdit("a\x00b"), 2048); err == nil {
		t.Fatal("embedded NUL accepted")
	}
	if _, err := RewriteEXIF(nil, commentEdit("日本"), 20); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatal(err)
	}
}

func TestOpaqueUserComment(t *testing.T) {
	for _, raw := range []string{"unknown\x00raw", "\x00\x00\x00\x00\x00\x00\x00\x00private", "ASCII\x00\x00\x00a\x00b", "UNICODE\x00\xff", "UNICODE\x00\x00\xd8", "JIS\x00\x00\x00\x00\x00\x01\x02"} {
		b := commentTIFF(binary.LittleEndian, raw)
		fields, err := ParseEXIF(b, len(b))
		if err != nil || len(fields[metadata.Comments]) != 0 {
			t.Fatal(fields, err)
		}
		out, err := RewriteEXIF(b, metadata.Patch{{Op: metadata.Remove, Field: metadata.Comments}}, 1024)
		if err != nil || bytes.Equal(out, b) {
			t.Fatal("opaque comment not removed", err)
		}
	}
}

func TestXMPUserComment(t *testing.T) {
	const translated = `<r:li xml:lang="de">Hallo</r:li>`
	xml := []byte(`<r:RDF xmlns:r="` + rdfNS + `" xmlns:e="` + exifNS + `"><r:Description><e:UserComment><r:Alt>` + translated + `<r:li xml:lang="x-default">old</r:li></r:Alt></e:UserComment></r:Description></r:RDF>`)
	for _, src := range [][]byte{nil, xml} {
		out, err := RewriteXMP(src, commentEdit("A & B"), 4096)
		if err != nil {
			t.Fatal(err)
		}
		f, err := ParseXMP(out, 4096)
		if err != nil || !slices.Equal(f[metadata.Comments], []string{"A & B"}) || !bytes.Contains(out, []byte(`xml:lang="x-default"`)) || src != nil && !bytes.Contains(out, []byte(translated)) {
			t.Fatal(string(out), f, err)
		}
		for _, privacy := range []metadata.Privacy{metadata.RemoveComments, metadata.RemovePersonalData} {
			clean, err := SanitizeXMP(out, privacy, 4096)
			if err != nil || bytes.Contains(clean, []byte("UserComment")) || bytes.Contains(clean, []byte("Hallo")) {
				t.Fatal(string(clean), err)
			}
		}
	}
}
