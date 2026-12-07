package picsetgo

import (
	"errors"
	"image"
	"io"
	"strings"
	"testing"
)

type failingReader struct{ err error }

func (r failingReader) Read(p []byte) (int, error) { return copy(p, "recognized"), r.err }

func TestDecodeReaderUsesExistingRegistry(t *testing.T) {
	isolatedRegistry(t)
	want := &Image{Image: image.NewGray(image.Rect(0, 0, 1, 1)), Format: "custom", Meta: map[string]any{"custom": true}, Warnings: []string{"note"}}
	Register(registryDecoder{name: "custom", match: func(b []byte) bool { return string(b) == "input" }, decode: func([]byte) (*Image, error) { return want, nil }})
	got, err := DecodeReader(io.NopCloser(strings.NewReader("input")))
	if err != nil || got != want {
		t.Fatalf("DecodeReader=%v,%v", got, err)
	}
	if got, err := DecodeReader(strings.NewReader("unknown")); got != nil || err == nil {
		t.Fatal("unknown input accepted")
	}
}

func TestDecodeReaderPreservesErrors(t *testing.T) {
	isolatedRegistry(t)
	cause := errors.New("broken reader")
	Register(registryDecoder{name: "custom", match: func([]byte) bool { t.Fatal("partial input must not be decoded"); return true }})
	if got, err := DecodeReader(failingReader{cause}); got != nil || !errors.Is(err, cause) {
		t.Fatalf("reader error=%v,%v", got, err)
	}
	if got, err := DecodeReader(nil); got != nil || err == nil {
		t.Fatal("nil reader accepted")
	}
}

func TestDecodeReaderPreservesDecodeError(t *testing.T) {
	isolatedRegistry(t)
	cause := errors.New("damaged input")
	Register(registryDecoder{name: "custom", match: func([]byte) bool { return true }, decode: func([]byte) (*Image, error) { return nil, cause }})
	got, err := DecodeReader(strings.NewReader("input"))
	var typed *DecodeError
	if got != nil || !errors.Is(err, cause) || !errors.As(err, &typed) || typed.Format != "custom" {
		t.Fatalf("decode error=%v,%v", got, err)
	}
}
