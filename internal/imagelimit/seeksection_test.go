package imagelimit

import (
	"bytes"
	"io"
	"testing"
)

func TestReadSeekerSection(t *testing.T) {
	r := bytes.NewReader([]byte("xxabcdef"))
	r.Seek(2, io.SeekStart)
	s, err := SeekableSection(struct{ io.ReadSeeker }{r})
	if err != nil || s == nil {
		t.Fatalf("section: %v", err)
	}
	var b [2]byte
	n, err := s.ReadAt(b[:], 3)
	pos, _ := r.Seek(0, io.SeekCurrent)
	if err != nil || n != 2 || string(b[:]) != "de" || pos != 2 || s.Size() != 6 {
		t.Fatalf("%q %v at %d, size %d", b, err, pos, s.Size())
	}
}
