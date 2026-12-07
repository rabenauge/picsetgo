package iff

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestByteRun1ByteAlignedBitplanes(t *testing.T) {
	const width, height, planes = 17, 2, 2
	rows := [][]byte{{0x80, 0, 0x80}, {0x40, 0, 0x80}, {0x20, 0, 0}, {0x10, 0, 0}}
	var padded, packed []byte
	for i, row := range rows {
		padded = append(padded, row...)
		padded = append(padded, 0)
		if i == 0 {
			// Split the first plane row into two packets, leaving an odd BODY.
			packed = append(packed, 1, row[0], row[1], 0, row[2])
		} else {
			packed = append(packed, 2, row[0], row[1], row[2])
		}
	}
	want, err := (Decoder{}).Decode(makeILBMForTest(t, width, height, planes, 0, nil, padded))
	if err != nil {
		t.Fatal(err)
	}
	makeCompressedILBM := func(body []byte, anno string) []byte {
		return makeIFFBitmapForTestWithChunks(t, "ILBM", width, height, planes, 0, 0, 0, 1, nil,
			[]testChunk{{"ANNO", []byte(anno)}}, body)
	}
	for _, data := range [][]byte{makeCompressedILBM(packed, "GWS/Windows 1.1w"), makeCompressedILBM(packed, "another writer"), makeCompressedILBM(append(bytes.Clone(packed), 0), "")} {
		got, err := (Decoder{}).Decode(data)
		if err != nil || !reflect.DeepEqual(got.Image, want.Image) {
			t.Fatalf("packed bitplanes differ from canonical ILBM, error %v", err)
		}
		if len(got.Warnings) == 0 || !strings.Contains(got.Warnings[0], "3 bytes per row (expected 4)") {
			t.Fatalf("missing row layout diagnostic: %v", got.Warnings)
		}
	}
	// A writer annotation on a correctly padded image is no reason to warn.
	var canonical []byte
	for _, row := range rows {
		canonical = append(canonical, 3)
		canonical = append(canonical, row...)
		canonical = append(canonical, 0)
	}
	if img, err := (Decoder{}).Decode(makeCompressedILBM(canonical, "GWS/Windows 1.1w")); err != nil || len(img.Warnings) != 0 {
		t.Fatalf("canonical layout: image=%v err=%v", img, err)
	}
	for _, data := range [][]byte{
		makeCompressedILBM(packed[:len(packed)-1], "GWS/Windows 1.1w"),
		makeCompressedILBM(append(bytes.Clone(packed), 1), "GWS/Windows 1.1w"),
		makeCompressedILBM(append([]byte{11}, bytes.Join(rows, nil)...), "GWS/Windows 1.1w"),
	} {
		if got, err := (Decoder{}).Decode(data); got != nil || err == nil {
			t.Fatalf("invalid packed data returned %v, %v", got, err)
		}
	}
}

func TestWrappedILBMBitmapAndConfig(t *testing.T) {
	bitmap := makeILBMForTest(t, 8, 1, 1, 0, nil, []byte{0x80, 0})
	wrap := func(child []byte) []byte {
		return animTestForm("ILBM", testChunk{"ANNO", []byte("Pattern")}, testChunk{"FORM", child[8:]})
	}
	wrapped := wrap(bitmap)
	want, err := (Decoder{}).Decode(bitmap)
	if err != nil {
		t.Fatal(err)
	}
	got, err := (Decoder{}).Decode(wrapped)
	if err != nil || !reflect.DeepEqual(got.Image, want.Image) || len(got.Warnings) != 1 || !strings.Contains(got.Warnings[0], "nested ILBM") || len(want.Warnings) != 0 {
		t.Fatalf("wrapped ILBM differs from the inner bitmap, error %v", err)
	}
	cfg, err := DecodeConfig(bytes.NewReader(wrapped))
	if err != nil || cfg.Width != 8 || cfg.Height != 1 {
		t.Fatalf("wrapped ILBM config = %+v, %v", cfg, err)
	}
	ambiguous := animTestForm("ILBM", testChunk{"FORM", bitmap[8:]}, testChunk{"FORM", bitmap[8:]})
	if _, err := (Decoder{}).Decode(ambiguous); err == nil || !strings.Contains(err.Error(), "multiple") {
		t.Fatalf("ambiguous ILBM wrapper returned %v", err)
	}
	if _, err := DecodeConfig(bytes.NewReader(wrap(wrapped))); err == nil {
		t.Fatal("unexpected recursive wrapper configuration")
	}
}
