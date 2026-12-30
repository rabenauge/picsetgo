package texture_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"testing"
	"testing/iotest"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/texture"
)

func pvrFixture(order binary.ByteOrder, blocks ...texture.PVRBlock) []byte {
	// Two levels of a 4x4 DXT1 cubemap array, including trailing bytes.
	b := make([]byte, 52)
	for off, word := range map[int]uint32{0: 0x03525650, 4: 2, 16: 1, 24: 4, 28: 4, 32: 1, 36: 2, 40: 6, 44: 2} {
		order.PutUint32(b[off:], word)
	}
	order.PutUint64(b[8:], 7)
	for _, block := range blocks {
		var header [12]byte
		order.PutUint32(header[:], block.FourCC)
		order.PutUint32(header[4:], block.Key)
		order.PutUint32(header[8:], uint32(len(block.Data)))
		b = append(b, header[:]...)
		b = append(b, block.Data...)
	}
	order.PutUint32(b[48:], uint32(len(b)-52))
	return append(append(b, bytes.Repeat([]byte{0x5a, 0xff}, 96)...), "trailing"...)
}

func TestPVRBlocks(t *testing.T) {
	one := texture.PVRBlock{FourCC: 0x03525650, Key: 3, Data: []byte{1, 0, 0}}
	two := texture.PVRBlock{FourCC: 0x12345678, Key: 0xffffffff, Data: []byte{0, 255, 1}}
	three := texture.PVRBlock{FourCC: 8, Key: 4, Data: []byte{}}
	four := texture.PVRBlock{FourCC: 9, Key: 4, Data: []byte{'t', 'e', 'x', 't', 0}}
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		b := pvrFixture(order, one, two, three)
		stream := bytes.NewBuffer(b)
		blocks, err := texture.ReadPVRBlocks(t.Context(), stream)
		if err != nil || !reflect.DeepEqual(blocks, []texture.PVRBlock{one, two, three}) || !bytes.Equal(stream.Bytes(), b[len(b)-200:]) {
			t.Fatalf("blocks %+v, remaining %d: %v", blocks, stream.Len(), err)
		}
		data, err := json.Marshal(blocks[1])
		if err != nil || string(data) != `{"fourCC":305419896,"key":4294967295,"data":"AP8B"}` {
			t.Fatalf("JSON %s, %v", data, err)
		}
		for _, src := range []io.Reader{bytes.NewReader(b), iotest.OneByteReader(bytes.NewReader(b))} {
			var out bytes.Buffer
			changes := []texture.PVRChange{
				{Op: metadata.Set, FourCC: two.FourCC, Key: two.Key, Data: []byte{42}},
				{Op: metadata.Remove, FourCC: three.FourCC, Key: three.Key},
				{Op: metadata.Add, FourCC: four.FourCC, Key: four.Key, Data: four.Data},
			}
			replaced := two
			replaced.Data = []byte{42}
			err = texture.RewritePVRBlocks(t.Context(), src, &out, changes)
			if err != nil || !bytes.Equal(out.Bytes(), pvrFixture(order, one, replaced, four)) {
				t.Fatalf("rewrite %v: %x, %v", order, out.Bytes(), err)
			}
			var roundtrip bytes.Buffer
			if err := texture.RewritePVRBlocks(t.Context(), bytes.NewReader(out.Bytes()), &roundtrip, nil); err != nil || !bytes.Equal(out.Bytes(), roundtrip.Bytes()) {
				t.Fatalf("empty patch %v", err)
			}
		}
	}
}

func TestPVRRejectsInvalidInputBeforeWriting(t *testing.T) {
	block := texture.PVRBlock{FourCC: 1, Key: 2, Data: []byte{0}}
	b := pvrFixture(binary.LittleEndian, block)
	set := []texture.PVRChange{{Op: metadata.Set, FourCC: 1, Key: 2, Data: []byte("x")}}
	check := func(src []byte, changes []texture.PVRChange, want error) {
		t.Helper()
		var out bytes.Buffer
		err := texture.RewritePVRBlocks(t.Context(), bytes.NewReader(src), &out, changes)
		if err == nil || want != nil && !errors.Is(err, want) || out.Len() != 0 {
			t.Errorf("wrote %d bytes, error %v, want %v", out.Len(), err, want)
		}
	}
	check(b[:len(b)-9], set, io.ErrUnexpectedEOF)
	check(pvrFixture(binary.LittleEndian, block, block), set, metadata.ErrInvalidPatch)
	for _, change := range []texture.PVRChange{{Op: "bad"}, {Op: metadata.Remove, Data: []byte("invalid")}, {Op: metadata.Set, FourCC: 0x03525650, Key: 3, Data: []byte{0}}} {
		check(b, []texture.PVRChange{change}, metadata.ErrInvalidPatch)
	}
	for _, off := range []int{0, 8, 24, 32, 36, 40, 44, 48, 60} {
		bad := bytes.Clone(b)
		binary.LittleEndian.PutUint32(bad[off:], 0xffffffff)
		check(bad, set, nil)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := texture.RewritePVRBlocks(ctx, bytes.NewReader(b), io.Discard, set); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled = %v", err)
	}
}

func TestPVRUniqueEditsLeaveRepeatedBlocksAlone(t *testing.T) {
	a := texture.PVRBlock{FourCC: 0xaabbccdd, Key: 0, Data: []byte{0, 255}}
	b := texture.PVRBlock{FourCC: a.FourCC, Key: a.Key, Data: []byte{2}}
	src := pvrFixture(binary.BigEndian, a, b)
	reader := bytes.NewReader(append([]byte("skip"), src...))
	reader.Seek(4, io.SeekStart)
	blocks, err := texture.ReadPVRBlocks(t.Context(), reader)
	if err != nil || reader.Len() != len(src) || !reflect.DeepEqual(blocks, []texture.PVRBlock{a, b}) {
		t.Fatalf("remaining %d blocks %v err %v", reader.Len(), blocks, err)
	}
	var out bytes.Buffer
	changes := []texture.PVRChange{
		{Op: metadata.Set, FourCC: 7, Key: 1, Data: []byte("drop")},
		{Op: metadata.Remove, FourCC: 7, Key: 1},
		{Op: metadata.Add, FourCC: 7, Key: 1},
	}
	if err := texture.RewritePVRBlocks(t.Context(), reader, &out, changes); err != nil || !bytes.Equal(out.Bytes(), pvrFixture(binary.BigEndian, a, b, texture.PVRBlock{FourCC: 7, Key: 1})) {
		t.Fatalf("ordered edits: %v, %x", err, out.Bytes())
	}
	if err := texture.RewritePVRBlocks(t.Context(), bytes.NewReader(out.Bytes()), io.Discard, changes[2:]); !errors.Is(err, metadata.ErrInvalidPatch) {
		t.Fatalf("duplicate add = %v", err)
	}
}

func TestPVRPayloadExtent(t *testing.T) {
	for _, tc := range []struct {
		name         string
		format       uint64
		depth, bytes int
	}{
		{"RGBA8 volume", 0x0808080861626772, 2, 4 * (4*4*2 + 2*2)},
		{"PVRTC1 minimum grid", 2, 1, 64},
		{"PVRTC2", 5, 1, 16},
		{"BC4", 12, 1, 16},
		{"ETC2", 22, 1, 16},
		{"ASTC 3D", 41, 3, 16 * (2*2 + 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			le := binary.LittleEndian
			b := pvrFixture(le)[:52+tc.bytes]
			le.PutUint64(b[8:], tc.format)
			le.PutUint32(b[32:], uint32(tc.depth))
			le.PutUint32(b[36:], 1)
			le.PutUint32(b[40:], 1)
			var out bytes.Buffer
			if err := texture.RewritePVRBlocks(t.Context(), bytes.NewReader(b), &out, nil); err != nil || !bytes.Equal(out.Bytes(), b) {
				t.Fatalf("valid: %v", err)
			}
			if err := texture.RewritePVRBlocks(t.Context(), bytes.NewReader(b[:len(b)-1]), io.Discard, nil); !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("truncated: %v", err)
			}
		})
	}
}

func TestPVRRejectsLegacyFormat(t *testing.T) {
	b := make([]byte, 52)
	for off, word := range map[int]uint32{0: 52, 4: 4, 8: 4, 16: 0x20, 44: 0x21525650, 48: 1} {
		binary.LittleEndian.PutUint32(b[off:], word)
	}
	if _, err := texture.ReadPVRBlocks(t.Context(), bytes.NewReader(b)); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatalf("v2 headers: %v", err)
	}
	if err := texture.RewritePVRBlocks(t.Context(), bytes.NewReader(b), io.Discard, nil); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatalf("v2 write: %v", err)
	}
}
