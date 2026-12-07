package iff

import (
	"bytes"
	"testing"
)

func FuzzIFFParsers(f *testing.F) {
	bmhd := []byte{0, 8, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 10, 10, 0, 8, 0, 1}
	base := animTestForm("ILBM", testChunk{"BMHD", bmhd}, testChunk{"CMAP", []byte{0, 0, 0, 255, 255, 255}}, testChunk{"BODY", []byte{0x80, 0}})
	f.Add([]byte{})
	f.Add(base)
	f.Add(animTestForm("PBM ", testChunk{"BMHD", bmhd}, testChunk{"BODY", []byte{0x80, 0}}))
	f.Add(animTestForm("ACBM", testChunk{"BMHD", bmhd}, testChunk{"ABIT", []byte{0x80, 0}}))
	f.Add(animTestFile(base, animTestForm("ILBM", testChunk{"ANHD", animTestHeader(1, 1)}, testChunk{"DLTA", animTestDelta()})))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 16384 {
			t.Skip()
		}
		original := bytes.Clone(data)
		bitmap, bitmapErr := parse(data)
		if (bitmap == nil) != (bitmapErr != nil) {
			t.Fatalf("parse returned bitmap=%v, error=%v", bitmap != nil, bitmapErr)
		}
		forms, animErr := animILBMForms(data)
		if animErr == nil {
			for _, form := range forms {
				frame, frameErr := parseANIMFrame(form)
				if (frame == nil) != (frameErr != nil) {
					t.Fatalf("parseANIMFrame returned frame=%v, error=%v", frame != nil, frameErr)
				}
			}
		}
		if !bytes.Equal(data, original) {
			t.Fatal("IFF parser mutated input")
		}
	})
}

func FuzzVDATParsers(f *testing.F) {
	plane := vdatTestPlane([]byte{2}, 0x8000)
	f.Add([]byte{})
	f.Add(plane)
	f.Add(vdatTestChunk(plane))
	f.Add(vdatTestChunk(vdatTestPlane([]byte{0xfe}, 0x8000, 0x4000)))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 16384 {
			t.Skip()
		}
		original := bytes.Clone(data)
		for _, expected := range []int{2, 4, 8, 16} {
			out, err := unpackVDATPlane(data, expected)
			if err == nil && len(out) != expected {
				t.Fatalf("VDAT plane length=%d, want %d", len(out), expected)
			}
		}
		out, err := unpackVDATBody(data, 2, 2, 1, 2)
		if err == nil && len(out) != 4 {
			t.Fatalf("VDAT BODY length=%d, want 4", len(out))
		}
		if !bytes.Equal(data, original) {
			t.Fatal("VDAT parser mutated input")
		}
	})
}
