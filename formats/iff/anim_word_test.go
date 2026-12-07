package iff

import (
	"bytes"
	"encoding/binary"
	"image"
	"testing"
)

// ANIM-7 stores data and opcodes in separate lists. Place data first as in
// Hofer's ANIM.op7 appendix so accidentally reading past it hits opcode bytes.
func anim7TestPlane(ops, values []byte) []byte {
	delta := make([]byte, 64)
	binary.BigEndian.PutUint32(delta[32:], 64)
	delta = append(delta, values...)
	binary.BigEndian.PutUint32(delta, uint32(len(delta)))
	return append(delta, ops...)
}

func animTestWords(values ...uint16) []byte {
	var out []byte
	for _, v := range values {
		out = binary.BigEndian.AppendUint16(out, v)
	}
	return out
}

func animTestLongs(values ...uint32) []byte {
	var out []byte
	for _, v := range values {
		out = binary.BigEndian.AppendUint32(out, v)
	}
	return out
}

func wordDeltaTestFrame(op byte, flags uint32, data []byte) []byte {
	header := animTestHeader(2, 9)
	header[0] = op
	binary.BigEndian.PutUint32(header[20:], flags)
	return animTestForm("ILBM", testChunk{"ANHD", header}, testChunk{"DLTA", data})
}

func TestANIMWordDeltas(t *testing.T) {
	// 47 visible pixels use three padded words in each of two planes.
	// Set operations update plane 0. Plane 1 starts at all ones and has
	// no delta, so spilling across plane boundaries also changes pixels.
	const width = 47
	row := []byte{0xab, 0xcd, 0x12, 0x34, 0x56, 0x78, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	base := makeILBMForTest(t, width, 4, 2, 0, nil, bytes.Repeat(row, 4))
	// Clear the first byte of plane 1 in frame 1. Frame 2 references the
	// base image two frames back, so all pixels should recover plane 1.
	clearPlane := animTestDelta(nil, []byte{1, 0, 4, 0, 0, 0, 0, 0, 0})
	intervening := animTestForm("ILBM", testChunk{"ANHD", animTestHeader(1, 1)}, testChunk{"DLTA", clearPlane})

	for _, tc := range []struct {
		name  string
		op    byte
		flags uint32
		delta []byte
	}{
		{"7 short", 7, 0, anim7TestPlane(
			[]byte{3, 1, 0, 2, 0x81, 3, 1, 0, 2, 0x81, 1, 0x84},
			animTestWords(0x1234, 0x0f01, 0x5678, 0xff30, 0xdead, 0xbeef, 0x1234, 0x5678))},
		// ANIM-7 has long data items throughout its separate data list.
		// The low half of each final-column long is padding.
		{"7 long", 7, 1, anim7TestPlane(
			[]byte{3, 1, 0, 2, 0x81, 1, 0x84},
			animTestLongs(0x12345678, 0x0f01ff30, 0xdead0000, 0xbeef0000, 0x12340000, 0x56780000))},
		{"8 short", 8, 0, animTestDelta(animTestWords(
			3, 1, 0, 2, 0x1234, 0x8001, 0x0f01,
			3, 1, 0, 2, 0x5678, 0x8001, 0xff30,
			1, 0x8004, 0xdead, 0xbeef, 0x1234, 0x5678))},
		// ANIM-8 explicitly switches both instructions and values to
		// words for the final two-byte column of an odd-word-wide plane.
		{"8 long", 8, 1, animTestDelta(append(
			animTestLongs(3, 1, 0, 2, 0x12345678, 0x80000001, 0x0f01ff30),
			animTestWords(1, 0x8004, 0xdead, 0xbeef, 0x1234, 0x5678)...))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := animTestFile(base, intervening, wordDeltaTestFrame(tc.op, tc.flags, tc.delta))
			original := bytes.Clone(data)
			img, err := (ANIMDecoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(data, original) {
				t.Fatal("decoder modified input")
			}
			if len(img.Frames) != 3 || img.Frames[2].Delay != 15 || img.Meta["animationOperation"] != int(tc.op) {
				t.Fatalf("incorrect animation timing, frames or metadata: %v", img.Meta)
			}

			want := [][]byte{
				{0xab, 0xcd, 0x12, 0x34, 0xde, 0xad},
				{0x12, 0x34, 0x56, 0x78, 0xbe, 0xef},
				{0x12, 0x34, 0x56, 0x78, 0x12, 0x34},
				{0x0f, 0x01, 0xff, 0x30, 0x56, 0x78},
			}
			for i, frame := range img.Frames {
				indexed := frame.Image.(*image.Paletted)
				for y := range 4 {
					for x := range width {
						plane0 := row[:6]
						upperBit := byte(2)
						if i == 1 && x < 8 {
							upperBit = 0
						}
						if i == 2 {
							plane0 = want[y]
						}
						expected := upperBit | ((plane0[x/8] >> (7 - x%8)) & 1)
						if got := indexed.ColorIndexAt(x, y); got != expected {
							t.Fatalf("frame %d, pixel (%d,%d) = %d, want %d", i, x, y, got, expected)
						}
					}
				}
			}
		})
	}
}

func TestANIMWordDeltasRejectInvalidStreams(t *testing.T) {
	base := makeILBMForTest(t, 32, 2, 1, 0, nil, []byte{0xff, 0x30, 0x12, 0x56, 0xff, 0x41, 0x30, 0xef})
	for _, tc := range []struct {
		name  string
		op    byte
		flags uint32
		delta []byte
	}{
		{"7 incomplete table", 7, 0, make([]byte, 63)},
		{"7 unknown option", 7, 2, make([]byte, 64)},
		{"8 unknown option with long words", 8, 0x41, make([]byte, 64)},
		{"7 truncated op", 7, 1, anim7TestPlane([]byte{1}, animTestLongs(0xffffffff))},
		{"7 truncated data crosses into opcodes", 7, 0, anim7TestPlane([]byte{1, 0x82, 0}, animTestWords(0x1234))},
		{"7 run exceeds height", 7, 1, anim7TestPlane([]byte{1, 0, 3}, animTestLongs(0))},
		{"8 truncated word", 8, 0, animTestDelta([]byte{0, 1, 0x80, 1, 0})},
		{"8 truncated long", 8, 1, animTestDelta(animTestLongs(1, 0x80000001))},
		{"8 skip exceeds height", 8, 0, animTestDelta(animTestWords(1, 3, 0))},
		{"8 excessive long opcode count", 8, 1, animTestDelta(animTestLongs(0xffffffff))},
		{"8 excessive long literal count", 8, 1, animTestDelta(animTestLongs(1, 0xffffffff))},
		{"8 excessive long repeat count", 8, 1, animTestDelta(animTestLongs(1, 0, 0xffffffff, 0))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := animTestFile(base, wordDeltaTestFrame(tc.op, tc.flags, tc.delta))
			original := bytes.Clone(data)
			if img, err := (ANIMDecoder{}).Decode(data); err == nil || img != nil {
				t.Fatalf("invalid delta decoded, err = %v", err)
			}
			if !bytes.Equal(data, original) {
				t.Fatal("decoder modified input on error")
			}
		})
	}
}
