package picsetgo

import (
	"errors"
	"image"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestDecodeReaderPreservesErrorDuringSignatureRead(t *testing.T) {
	isolatedRegistry(t)
	cause := errors.New("signature read failed")
	readCount := 0
	r := testStreamReader(func(b []byte) (int, error) {
		readCount++
		if readCount == 1 {
			return copy(b, "DD"), cause
		}
		return 0, io.EOF
	})
	if _, err := DecodeReader(r); !errors.Is(err, cause) {
		t.Fatalf("DecodeReader error = %v, want %v", err, cause)
	}
}

type testStreamReader func([]byte) (int, error)

func (r testStreamReader) Read(p []byte) (int, error) { return r(p) }

type trackedReadCloser struct {
	io.Reader
	closed bool
}

func (r *trackedReadCloser) Close() error { r.closed = true; return nil }

func TestDecodeReaderStreamBoundariesAndOwnership(t *testing.T) {
	isolatedRegistry(t)
	want := &Image{Image: image.NewGray(image.Rect(0, 0, 1, 1)), Format: "stream"}
	Register(registryDecoder{
		name:  "stream",
		match: func(data []byte) bool { return string(data) == "complete input" },
		decode: func(data []byte) (*Image, error) {
			if string(data) != "complete input" {
				t.Fatalf("decoder input = %q", data)
			}
			return want, nil
		},
	})
	for _, tc := range []struct {
		name string
		wrap func(io.Reader) io.Reader
	}{
		{"one byte at a time", iotest.OneByteReader},
		{"short reads", iotest.HalfReader},
		{"data with EOF", iotest.DataErrReader},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &trackedReadCloser{Reader: tc.wrap(strings.NewReader("complete input"))}
			got, err := DecodeReader(r)
			if err != nil || got != want {
				t.Fatalf("DecodeReader = %v, %v", got, err)
			}
			if r.closed {
				t.Fatal("DecodeReader closed the caller's reader")
			}
		})
	}
}
