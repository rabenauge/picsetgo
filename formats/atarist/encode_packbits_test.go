package atarist

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

func TestPCPackBitsPacketsAndBlockBoundaries(t *testing.T) {
	// High resolution has one plane, so the native screen is already in plane
	// order. Hand-built bytes isolate literal/repeat packets and 40-byte blocks.
	m := Mode{Width: 640, Height: 400, Planes: 1}
	screen := make([]byte, 32000)
	for i := 0; i < 40; i++ {
		screen[i] = byte(i)
	}
	for i := 40; i < 80; i++ {
		screen[i] = 0xaa
	}
	copy(screen[80:], []byte{0xaa, 0xaa, 0xbb, 0xbb, 0xbb})
	for i := 0; i < 35; i++ {
		screen[85+i] = byte(i)
	}
	want := []byte{39} // forty literal bytes
	for i := 0; i < 40; i++ {
		want = append(want, byte(i))
	}
	want = append(want, 0xd9, 0xaa) // forty repeated bytes, ending at the block boundary
	want = append(want, 1, 0xaa, 0xaa, 0xfe, 0xbb, 34)
	for i := 0; i < 35; i++ {
		want = append(want, byte(i))
	}
	want = append(want, bytes.Repeat([]byte{0xd9, 0}, 797)...)
	got, err := packNativePC(context.Background(), nil, screen, m)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("unexpected PackBits packets: error=%v, got %x, want %x", err, got, want)
	}
}

func TestPCPackingCancellation(t *testing.T) {
	m := Mode{Width: 320, Height: 200, Planes: 4}
	for _, polls := range []int{1, 100, 201, 600} {
		ctx := &exportPollContext{Context: context.Background(), remaining: polls}
		data, err := packNativePC(ctx, nil, make([]byte, 32000), m)
		if !errors.Is(err, context.Canceled) || data != nil {
			t.Fatalf("cancellation during transpose/packing after %d polls: %v, %d bytes", polls, err, len(data))
		}
	}
}

func TestPCRejectsOversizedOutputBeforeWriting(t *testing.T) {
	half := make([]byte, 32<<20)
	r := Raster{ModeID: "st-low", Width: 320, Height: 200, Indices: make([]byte, 64000),
		Preserved: []Section{{ID: "degas.trailing", Data: half}, {ID: "degas.trailing", Data: half}}}
	var out bytes.Buffer
	// The sections alone fit the 64 MiB limit; header and compressed payload
	// must count towards the total before any bytes reach the writer.
	if _, err := EncodeContext(context.Background(), &out, r, "atari-st.degas-compressed", EncodeOptions{PreserveUnknown: true}); err == nil || out.Len() != 0 {
		t.Fatalf("oversized output: error=%v, written=%d", err, out.Len())
	}
}

func TestPCWriterErrorsIncludingPreservedSections(t *testing.T) {
	r := Raster{ModeID: "st-low", Width: 320, Height: 200, Indices: make([]byte, 64000),
		ColorAnimation: make([]byte, 32), Preserved: []Section{{ID: "degas.trailing", Data: []byte{1, 2, 3}}}}
	failure := errors.New("write failed")
	for _, accepted := range []int{0, 1, 2, 3} {
		writer := &failingSectionWriter{remaining: accepted, err: failure}
		_, err := EncodeContext(context.Background(), writer, r, "atari-st.degas-compressed", EncodeOptions{PreserveUnknown: true})
		if !errors.Is(err, failure) {
			t.Fatalf("after %d sections: %v", accepted, err)
		}
	}
}
