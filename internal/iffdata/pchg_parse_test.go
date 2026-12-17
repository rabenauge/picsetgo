package iffdata

import (
	"encoding/binary"
	"image/color"
	"reflect"
	"testing"
)

func TestParsePCHGSmall(t *testing.T) {
	chunk := []byte{
		0, 0, 0, 1, 0xff, 0xfe, 0, 34, 0, 2, 0, 1, 0, 18, 0, 2, 0, 0, 0, 3,
		0x80, 0, 0, 0, 0x40, 0, 0, 0,
		1, 1, 0x1a, 0xbc, 0x20, 0x01,
		1, 0, 0x1f, 0x09,
	}
	want := []PaletteChangeLine{
		{-2, []RegisterChange{{1, color.NRGBA{170, 187, 204, 255}}, {18, color.NRGBA{0, 0, 17, 255}}}},
		{31, []RegisterChange{{1, color.NRGBA{255, 0, 153, 255}}}},
	}
	got, err := ParsePCHG(t.Context(), chunk)
	if err != nil || !reflect.DeepEqual(got.Lines, want) {
		t.Fatalf("parsePCHG = %+v, %v; want %+v", got, err, want)
	}
}

func TestParsePCHGBig(t *testing.T) {
	for _, tc := range []struct{ flags, alpha byte }{{2, 255}, {6, 73}} {
		chunk := []byte{
			0, 0, 0, tc.flags, 0, 3, 0, 1, 0, 1, 4, 1, 4, 1, 0, 1, 0, 0, 0, 1,
			0x80, 0, 0, 0, 0, 1, 4, 1, 73, 29, 37, 41,
		}
		want := []PaletteChangeLine{{3, []RegisterChange{{1025, color.NRGBA{29, 41, 37, tc.alpha}}}}}
		got, err := ParsePCHG(t.Context(), chunk)
		if err != nil || !reflect.DeepEqual(got.Lines, want) {
			t.Fatalf("flags %d: parsePCHG = %+v, %v; want %+v", tc.flags, got, err, want)
		}
	}
}

// Codes for the line data are 00 = 0x80, 01 = 0, 10 = 1, 11 = 0x12.
// Both root branches lead to internal nodes. Its right subtree is six bytes back.
func compressedPCHGSample() []byte {
	return []byte{
		0, 1, 0, 1, 0, 0, 0, 1, 0, 1, 0, 1, 0, 1, 0, 1, 0, 0, 0, 1,
		0, 0, 0, 10, 0, 0, 0, 8,
		1, 1, 0, 0x12, 1, 0x80, 0, 0, 0xff, 0xfa,
		0x15, 0x9e, 0, 0,
	}
}

func TestParsePCHGHuffman(t *testing.T) {
	got, err := ParsePCHG(t.Context(), compressedPCHGSample())
	want := []PaletteChangeLine{{0, []RegisterChange{{1, color.NRGBA{34, 0, 17, 255}}}}}
	if err != nil || !reflect.DeepEqual(got.Lines, want) {
		t.Fatalf("parsePCHG = %+v, %v; want %+v", got, err, want)
	}
}

func TestParsePCHGMalformed(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func([]byte) []byte
	}{
		{"short header", func(b []byte) []byte { return b[:19] }},
		{"unknown compression", func(b []byte) []byte { b[1] = 7; return b }},
		{"conflicting record formats", func(b []byte) []byte { b[3] = 3; return b }},
		{"missing record format", func(b []byte) []byte { b[3] = 0; return b }},
		{"truncated compression header", func(b []byte) []byte { return b[:27] }},
		{"odd tree size", func(b []byte) []byte { b[23] = 9; return b }},
		{"out of bounds tree", func(b []byte) []byte { b[23] = 40; return b }},
		{"bad right offset", func(b []byte) []byte { b[37] = 0xe0; return b }},
		{"misaligned right offset", func(b []byte) []byte { b[37] = 0xfb; return b }},
		{"oversized expansion", func(b []byte) []byte { binary.BigEndian.PutUint32(b[24:], 0xffffffff); return b }},
		{"truncated bitstream", func(b []byte) []byte { return b[:39] }},
		{"extra compressed longword", func(b []byte) []byte { return append(b, 0, 0, 0, 0) }},
		{"wrong changed lines", func(b []byte) []byte { b[9] = 0; return b }},
		{"wrong total changes", func(b []byte) []byte { b[19] = 0; return b }},
		{"too many changes in a line", func(b []byte) []byte { b[15] = 0; return b }},
		{"out of range register", func(b []byte) []byte { b[11], b[13] = 2, 3; return b }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParsePCHG(t.Context(), tc.change(compressedPCHGSample())); err == nil {
				t.Fatal("accepted malformed PCHG")
			}
		})
	}
}
