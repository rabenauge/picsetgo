package iff

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

func TestANIM5RejectsMalformedDeltaStreams(t *testing.T) {
	base := makeILBMForTest(t, 16, 4, 1, 0, []byte{0, 0, 0, 255, 255, 255}, make([]byte, 8))
	offsetDelta := func(offset uint32) []byte {
		delta := make([]byte, 65)
		binary.BigEndian.PutUint32(delta[:4], offset)
		return delta
	}
	for _, tc := range []struct {
		name    string
		delta   []byte
		message string
	}{
		{"short offset table", make([]byte, 63), "offset table is truncated"},
		{"offset inside table", offsetDelta(63), "invalid ANIM-5 plane 0 offset"},
		{"offset at end", offsetDelta(65), "invalid ANIM-5 plane 0 offset"},
		{"maximum offset", offsetDelta(0xffffffff), "invalid ANIM-5 plane 0 offset"},
		{"missing second column", animTestDelta([]byte{0}), "column 1 is truncated"},
		{"missing operation", animTestDelta([]byte{1}), "operation is truncated"},
		{"missing repeat count", animTestDelta([]byte{1, 0}), "run is truncated"},
		{"missing repeat value", animTestDelta([]byte{1, 0, 2}), "run is truncated"},
		{"repeat past height", animTestDelta([]byte{1, 0, 5, 0x80}), "run exceeds image height"},
		{"missing literal value", animTestDelta([]byte{1, 0x82, 0x80}), "literal is truncated"},
		{"literal past height", animTestDelta([]byte{1, 0x85, 0, 0, 0, 0, 0}), "literal exceeds image height"},
		{"skip past height", animTestDelta([]byte{1, 5}), "skip exceeds image height"},
		{"repeat after skip past height", animTestDelta([]byte{2, 3, 0, 2, 0x80}), "run exceeds image height"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			frame := animTestForm("ILBM", testChunk{"ANHD", animTestHeader(1, 1)}, testChunk{"DLTA", tc.delta})
			data := animTestFile(base, frame)
			original := bytes.Clone(data)
			img, err := (ANIMDecoder{}).Decode(data)
			if err == nil || img != nil {
				t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
			}
			if !strings.Contains(err.Error(), "decode ANIM frame 1") || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("error=%q, want frame number and %q", err, tc.message)
			}
			if !bytes.Equal(data, original) {
				t.Fatal("failed Decode mutated input")
			}
		})
	}
}

func TestANIMRejectsMalformedFrames(t *testing.T) {
	base := makeILBMForTest(t, 16, 4, 1, 0, nil, make([]byte, 8))
	header := animTestHeader(1, 1)
	delta := animTestDelta()
	badOperation := bytes.Clone(header)
	badOperation[0] = 9
	xorHeader := bytes.Clone(header)
	binary.BigEndian.PutUint32(xorHeader[20:24], 2)
	truncatedChunk := animTestForm("ILBM", testChunk{"ANHD", header})
	binary.BigEndian.PutUint32(truncatedChunk[16:20], 0xffffffff)
	for _, tc := range []struct {
		name    string
		frame   []byte
		message string
	}{
		{"missing ANHD", animTestForm("ILBM", testChunk{"DLTA", delta}), "missing ANHD"},
		{"short ANHD", animTestForm("ILBM", testChunk{"ANHD", header[:23]}), "ANHD too short"},
		{"missing DLTA", animTestForm("ILBM", testChunk{"ANHD", header}), "missing DLTA"},
		{"empty DLTA", animTestForm("ILBM", testChunk{"ANHD", header}, testChunk{"DLTA", nil}), "missing DLTA"},
		{"unsupported operation", animTestForm("ILBM", testChunk{"ANHD", badOperation}, testChunk{"DLTA", delta}), "unsupported ANIM operation 9"},
		{"XOR run past height", animTestForm("ILBM", testChunk{"ANHD", xorHeader}, testChunk{"DLTA", animTestDelta([]byte{1, 0, 5, 0x80})}), "run exceeds image height"},
		{"incomplete palette entry", animTestForm("ILBM", testChunk{"ANHD", header}, testChunk{"CMAP", []byte{255}}, testChunk{"DLTA", delta}), "CMAP size is not divisible by 3"},
		{"truncated chunk", truncatedChunk, "ANIM frame chunk \"ANHD\" is truncated"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img, err := (ANIMDecoder{}).Decode(animTestFile(base, tc.frame))
			if err == nil || img != nil {
				t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
			}
			if !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("error=%q, want %q", err, tc.message)
			}
		})
	}
}

func TestANIMRejectsMalformedContainers(t *testing.T) {
	base := makeILBMForTest(t, 16, 4, 1, 0, nil, make([]byte, 8))
	valid := animTestFile(base)
	truncatedNested := bytes.Clone(valid)
	binary.BigEndian.PutUint32(truncatedNested[16:20], 0xffffffff)
	trueColor := makeILBMForTest(t, 16, 4, 24, 0, nil, make([]byte, 192))
	for _, tc := range []struct {
		name    string
		data    []byte
		message string
	}{
		{"invalid signature", []byte("not an animation"), "not an IFF ANIM FORM"},
		{"empty container", animTestFile(), "contains no ILBM frames"},
		{"truncated container", valid[:len(valid)-1], "IFF ANIM FORM is truncated"},
		{"truncated nested form", truncatedNested, "ANIM chunk \"FORM\" is truncated"},
		{"missing initial bitmap", animTestFile(animTestForm("ILBM")), "decode initial ANIM frame"},
		{"unsupported initial depth", animTestFile(trueColor), "unsupported ANIM bitplane count 24"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img, err := (ANIMDecoder{}).Decode(tc.data)
			if err == nil || img != nil {
				t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
			}
			if !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("error=%q, want %q", err, tc.message)
			}
		})
	}
}
