package iff

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func TestEncodeANIM5DeltaVerticalOperations(t *testing.T) {
	const rowBytes, planes, height = 4, 3, 700
	const stride = rowBytes * planes
	previous := bytes.Repeat([]byte{0xa5}, stride*height)
	current := bytes.Clone(previous)
	for y := 257; y < 514; y++ {
		current[y*stride+1] = 0
	}
	for y := 0; y < 260; y++ {
		current[y*stride+2*rowBytes+3] = byte(y%100 + 1)
	}
	current[len(current)-1] = 0x80
	want := bytes.Clone(current)
	delta := encodeANIM5Delta(previous, current, rowBytes, planes, height)
	if len(delta) < 64 || len(delta) > 360 {
		t.Fatalf("run, literals and skips encoded in %d bytes", len(delta))
	}
	if binary.BigEndian.Uint32(delta) != 64 || binary.BigEndian.Uint32(delta[4:]) != 0 ||
		binary.BigEndian.Uint32(delta[8:]) <= 64 || !bytes.Equal(delta[12:64], make([]byte, 52)) {
		t.Fatalf("unexpected plane offsets %x", delta[:64])
	}
	decoded := bytes.Clone(previous)
	if err := applyANIM5Delta(decoded, delta, &animHeader{}, rowBytes, stride, planes, height); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decoded, want) || !bytes.Equal(current, want) ||
		!bytes.Equal(previous, bytes.Repeat([]byte{0xa5}, len(want))) {
		t.Fatal("delta round trip or source preservation failed")
	}
}

func TestEncodeANIM5DeltaColumnOperationLimit(t *testing.T) {
	const height = 255 * 255
	previous := make([]byte, 2*(height+1))
	current := bytes.Clone(previous)
	for y := range height + 1 {
		current[2*y] = 0xff
	}
	delta := encodeANIM5Delta(previous[:2*height], current[:2*height], 2, 1, height)
	if len(delta) <= 64 || delta[64] != 255 {
		t.Fatal("expected a column with 255 operations")
	}
	decoded := bytes.Clone(previous[:2*height])
	if err := applyANIM5Delta(decoded, delta, &animHeader{}, 2, 2, 1, height); err != nil || !bytes.Equal(decoded, current[:2*height]) {
		t.Fatalf("maximum length column failed to round trip, err=%v", err)
	}
	if encodeANIM5Delta(previous, current, 2, 1, height+1) != nil {
		t.Fatal("expected keyframe for a column requiring at least 256 operations")
	}
}

func TestEncodeANIM5DeltaFragmentedColumn(t *testing.T) {
	const height = 1500
	previous := make([]byte, 2*height)
	current := bytes.Clone(previous)
	for y := 0; y < height; y += 6 {
		current[y*2] = byte(y%251 + 1)
	}
	delta := encodeANIM5Delta(previous, current, 2, 1, height)
	if delta == nil {
		t.Fatal("fragmented column fits in one delta using literal blocks")
	}
	decoded := bytes.Clone(previous)
	if err := applyANIM5Delta(decoded, delta, &animHeader{}, 2, 2, 1, height); err != nil || !bytes.Equal(decoded, current) {
		t.Fatalf("fragmented column failed to round trip, err=%v", err)
	}
}

func TestEncodeANIM5DeltaSizeAndLayout(t *testing.T) {
	previous := make([]byte, 68)
	current := bytes.Clone(previous)
	if delta := encodeANIM5Delta(previous, current, 2, 1, 34); !bytes.Equal(delta, make([]byte, 64)) {
		t.Fatalf("unchanged frame delta = %x", delta)
	}
	current[0] = 7
	if encodeANIM5Delta(previous, current, 2, 1, 34) == nil || encodeANIM5Delta(previous[:2], current[:2], 2, 1, 1) == nil {
		t.Fatal("small frames need a vertical delta for standard double-buffered players")
	}
	for _, layout := range [][3]int{{2, 1, 33}, {2, 0, 34}, {0, 1, 34}, {2, 1, -1}, {1, 17, 4}, {math.MaxInt, 2, 34}} {
		if encodeANIM5Delta(previous, current, layout[0], layout[1], layout[2]) != nil {
			t.Fatalf("expected keyframe for invalid layout %v", layout)
		}
	}
	if encodeANIM5Delta(previous[:67], current, 2, 1, 34) != nil {
		t.Fatal("expected keyframe for mismatched buffers")
	}
}
