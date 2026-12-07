package testfixture

import (
	"compress/gzip"
	"io"
	"os"
	"testing"
)

// ReadGzip loads a versioned compressed fixture of known uncompressed size.
func ReadGzip(t testing.TB, path string, size int64) []byte {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, size+1))
	if err != nil || int64(len(data)) != size {
		t.Fatalf("%s: got %d bytes, want %d, error %v", path, len(data), size, err)
	}
	return data
}
