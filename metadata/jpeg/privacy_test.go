package jpeg

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func privacyJPEG(t *testing.T, data []byte, p metadata.Privacy) []byte {
	t.Helper()
	var r metadata.Registry
	if err := r.Register(Adapter{}); err != nil {
		t.Fatal(err)
	}
	var dst bytes.Buffer
	if err := r.Sanitize(t.Context(), "jpeg", bytes.NewReader(data), &dst, p); err != nil {
		t.Fatal(err)
	}
	if _, err := parseJPEG(t.Context(), dst.Bytes()); err != nil {
		t.Fatal(err)
	}
	return dst.Bytes()
}

func TestPrivacyDuplicatePackets(t *testing.T) {
	base := sourceJPEG(t)
	exif, err := rewriteEXIF(nil, metadata.Patch{{Op: metadata.Set, Field: metadata.Authors, Values: []string{"private-exif"}}, {Op: metadata.Set, Field: metadata.Copyright, Values: []string{"notice"}}})
	if err != nil {
		t.Fatal(err)
	}
	xmp := []byte(xmpHeader + `<r:RDF xmlns:r="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns:d="http://purl.org/dc/elements/1.1/" xmlns:x="urn:custom"><r:Description x:GPSLatitude="private-location" d:creator="private-attr" d:title="keep" d:rights="license"><x:History><r:Seq><r:li>private-log</r:li></r:Seq></x:History><x:LensSerialNumber>private-lens</x:LensSerialNumber><x:UserComment>private-note</x:UserComment></r:Description></r:RDF>`)
	iim := append([]byte{28, 2, 80, 0, 9}, []byte("private-i")...)
	iim = append(iim, 28, 2, 116, 0, 3, 'C', 'C', '0')
	app := append([]byte(photoshopID), fixtureResource(1028, iim)...)
	app = append(app, fixtureResource(1036, []byte("private-thumb"))...)
	orig := withSegments(base, segmentBytes(0xe1, exif), segmentBytes(0xe1, xmp), segmentBytes(0xe1, xmp), segmentBytes(0xed, app), segmentBytes(0xfe, []byte("private-com")))
	partial := privacyJPEG(t, orig, metadata.RemoveGPS|metadata.RemoveHistory|metadata.RemoveComments)
	for _, s := range []string{"private-location", "private-log", "private-com", "private-note"} {
		if bytes.Contains(partial, []byte(s)) {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"private-lens", "private-exif", "private-i", "private-thumb", "keep"} {
		if !bytes.Contains(partial, []byte(s)) {
			t.Fatal(s)
		}
	}
	clean := privacyJPEG(t, orig, metadata.RemovePersonalData|metadata.KeepCopyright)
	if bytes.Contains(clean, []byte("private")) || !bytes.Contains(clean, []byte("keep")) || !bytes.HasSuffix(clean, base[2:]) {
		t.Fatalf("personal data: %q", clean)
	}
	rights := privacyJPEG(t, orig, metadata.StripMetadata|metadata.KeepCopyright)
	for _, s := range []string{"notice", "license", "CC0"} {
		if !bytes.Contains(rights, []byte(s)) {
			t.Fatal(s)
		}
	}
	if bytes.Contains(rights, []byte("private")) || bytes.Contains(rights, []byte("keep")) {
		t.Fatal("unwanted data")
	}
	if !bytes.Equal(privacyJPEG(t, orig, metadata.StripMetadata), base) {
		t.Fatal("image data changed")
	}
}

func TestPrivacyEXIFDirectories(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		b := make([]byte, 194)
		copy(b, "II")
		if order == binary.BigEndian {
			copy(b, "MM")
		}
		u16, u32 := order.PutUint16, order.PutUint32
		u16(b[2:], 42)
		u32(b[4:], 8)
		entry := func(i int, tag, kind uint16, count, value uint32) {
			u16(b[i:], tag)
			u16(b[i+2:], kind)
			u32(b[i+4:], count)
			u32(b[i+8:], value)
		}
		u16(b[8:], 2)
		entry(10, 0x8769, 4, 1, 38)
		entry(22, 0x8825, 4, 1, 68)
		u32(b[34:], 86)
		u16(b[38:], 2)
		entry(40, 0xa431, 2, 10, 116)
		entry(52, 0xa435, 2, 10, 126)
		u16(b[68:], 1)
		entry(70, 1, 2, 10, 136)
		u16(b[86:], 2)
		entry(88, 513, 4, 1, 146)
		entry(100, 514, 4, 1, 12)
		for i, s := range map[int]string{116: "body-1234", 126: "lens-1234", 136: "gps-12345", 146: "thumb-123456", 158: "dead-bytes"} {
			copy(b[i:], s)
		}
		orig := withSegments(sourceJPEG(t), segmentBytes(0xe1, append([]byte(exifID), b...)))
		cases := map[metadata.Privacy]string{metadata.RemoveGPS: "gps-12345", metadata.RemoveCameraSerial: "body-1234", metadata.RemoveLensSerial: "lens-1234", metadata.RemoveThumbnails: "thumb-123456"}
		for flag := range cases {
			out := privacyJPEG(t, orig, flag)
			for other, value := range cases {
				if bytes.Contains(out, []byte(value)) == (other == flag) {
					t.Errorf("%v flag %v field %v", order, flag, value)
				}
			}
			if bytes.Contains(out, []byte("dead-bytes")) {
				t.Fatal("unreferenced data survived")
			}
		}
	}
}

func TestPrivacyUnsafeSources(t *testing.T) {
	var r metadata.Registry
	if err := r.Register(Adapter{}); err != nil {
		t.Fatal(err)
	}
	for _, seg := range [][]byte{segmentBytes(0xe2, []byte("MPF\x00")), segmentBytes(0xe1, []byte(extendedHeader))} {
		var out bytes.Buffer
		if err := r.Sanitize(t.Context(), "jpeg", bytes.NewReader(withSegments(sourceJPEG(t), seg)), &out, metadata.RemoveGPS); !errors.Is(err, metadata.ErrUnsupported) || out.Len() != 0 {
			t.Fatal(err)
		}
	}
}
