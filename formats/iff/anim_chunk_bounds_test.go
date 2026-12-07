package iff

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
)

func TestANIMRejectsPartialChunkHeadersInsideFORM(t *testing.T) {
	base := makeILBMForTest(t, 8, 1, 1, 0, []byte{0, 0, 0, 255, 255, 255}, []byte{0x80, 0})
	frame := animTestForm("ILBM", testChunk{"ANHD", animTestHeader(1, 1)}, testChunk{"DLTA", animTestDelta()})
	valid := animTestFile(base, frame)

	for count := 1; count < 8; count++ {
		trailing := bytes.Repeat([]byte{0xaa}, count)
		t.Run(fmt.Sprintf("outer/%d", count), func(t *testing.T) {
			data := append(bytes.Clone(valid), trailing...)
			binary.BigEndian.PutUint32(data[4:8], uint32(len(data)-8))
			checkANIMErrorWithoutMutation(t, data, "incomplete ANIM chunk header")
		})
		t.Run(fmt.Sprintf("frame/%d", count), func(t *testing.T) {
			partial := append(bytes.Clone(frame), trailing...)
			binary.BigEndian.PutUint32(partial[4:8], uint32(len(partial)-8))
			checkANIMErrorWithoutMutation(t, animTestFile(base, partial), "incomplete ANIM frame chunk header")
		})
	}
}

func TestANIMRejectsFORMSizeBelowTypeLength(t *testing.T) {
	base := makeILBMForTest(t, 8, 1, 1, 0, nil, []byte{0, 0})
	data := animTestFile(base)
	binary.BigEndian.PutUint32(data[4:8], 3)
	checkANIMErrorWithoutMutation(t, data, "invalid IFF ANIM FORM size")
}

func checkANIMErrorWithoutMutation(t *testing.T, data []byte, message string) {
	t.Helper()
	original := bytes.Clone(data)
	img, err := (ANIMDecoder{}).Decode(data)
	if err == nil || img != nil || !strings.Contains(err.Error(), message) {
		t.Fatalf("Decode = (%v, %v), want %q", img, err, message)
	}
	if !bytes.Equal(data, original) {
		t.Fatal("failed Decode mutated input")
	}
}
