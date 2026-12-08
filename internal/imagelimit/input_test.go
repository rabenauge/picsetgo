package imagelimit

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestReadInputAtLimit(t *testing.T) {
	const limit = 4
	for _, input := range []string{"", "abc", "abcd"} {
		got, err := readInput(strings.NewReader(input), limit)
		if err != nil || string(got) != input {
			t.Fatalf("readInput(%q) = %q, %v", input, got, err)
		}
	}
}

func TestReadInputStopsAtFirstExcessByte(t *testing.T) {
	const limit = 4
	r := strings.NewReader("abcdefghi")
	data, err := readInput(r, limit)
	if data != nil || !errors.Is(err, ErrInputTooLarge) || r.Len() != 4 {
		t.Fatalf("readInput = %q, %v; %d bytes left", data, err, r.Len())
	}
}

func TestReadInputFromMemoryOwnsRemainder(t *testing.T) {
	for _, r := range []io.Reader{bytes.NewBufferString("prefixdata"), bytes.NewReader([]byte("prefixdata")), strings.NewReader("prefixdata")} {
		if _, err := io.CopyN(io.Discard, r, 6); err != nil {
			t.Fatal(err)
		}
		got, err := readInput(r, 4)
		if b, ok := r.(*bytes.Buffer); ok {
			b.WriteString("overwrite the backing buffer")
		}
		if err != nil || string(got) != "data" {
			t.Errorf("%T returned %q, %v", r, got, err)
		}
	}
}
