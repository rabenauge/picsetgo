package workbench

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/png"
	"testing"
)

type guarded struct{ data []byte }

func (g guarded) ReadAt(p []byte, off int64) (int, error) {
	// Any request that overlaps compressed IDAT data is an error.
	for start := 0; start < len(g.data); {
		idx := bytes.Index(g.data[start:], []byte("IDAT"))
		if idx < 0 {
			break
		}
		begin := start + idx + 4
		end := begin + int(binary.BigEndian.Uint32(g.data[begin-8:]))
		if int(off) < end && int(off)+len(p) > begin {
			return 0, errors.New("read pixels")
		}
		start = end
	}
	return bytes.NewReader(g.data).ReadAt(p, off)
}

func TestMatchPNGAt(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	icon := []byte("\x00\x00\x00\x01icOnA")
	icon = binary.BigEndian.AppendUint32(icon, crc32.ChecksumIEEE(icon[4:]))
	single := append(append(bytes.Clone(b[:33]), icon...), b[33:]...)
	corrupt := bytes.Clone(single)
	corrupt[42] ^= 1
	pair := append(bytes.Clone(b), b...)
	for _, tc := range []struct {
		b    []byte
		want bool
	}{{b, false}, {pair, true}, {single, true}, {corrupt, false}, {pair[:len(pair)-1], false}} {
		if MatchPNGAt(guarded{tc.b}, int64(len(tc.b))) != tc.want {
			t.Fatal(len(tc.b), tc.want)
		}
	}
}
