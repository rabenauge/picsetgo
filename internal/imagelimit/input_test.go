package imagelimit

import (
	"errors"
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
