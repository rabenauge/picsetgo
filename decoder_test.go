package picsetgo

import (
	"errors"
	"strings"
	"testing"
)

type testDecoder struct {
	format string
	info   FormatInfo
	match  bool
	err    error
}

func (d testDecoder) Format() string                { return d.format }
func (d testDecoder) Match([]byte) bool             { return d.match }
func (d testDecoder) Decode([]byte) (*Image, error) { return nil, d.err }
func (d testDecoder) FormatInfo() FormatInfo        { return d.info }

func TestDecodeWarnsAboutRecognizedInvalidInput(t *testing.T) {
	mu.Lock()
	old := decoders
	decoders = nil
	mu.Unlock()
	defer func() {
		mu.Lock()
		decoders = old
		mu.Unlock()
	}()

	cause := errors.New("truncated payload")
	Register(testDecoder{format: "test", match: true, err: cause})

	_, err := Decode([]byte("recognized test data"))
	if err == nil {
		t.Fatal("Decode succeeded, want error")
	}
	if !errors.Is(err, cause) {
		t.Fatalf("errors.Is(err, cause) = false: %v", err)
	}
	var decodeErr *DecodeError
	if !errors.As(err, &decodeErr) {
		t.Fatalf("error type = %T, want *DecodeError", err)
	}
	if decodeErr.Format != "test" {
		t.Fatalf("format = %q, want test", decodeErr.Format)
	}
	for _, part := range []string{"recognized input", "corrupt", "non-standard", "unsupported variant", "truncated payload"} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q does not contain %q", err, part)
		}
	}
}

func TestRegisteredFormatInfos(t *testing.T) {
	mu.Lock()
	old := decoders
	decoders = nil
	mu.Unlock()
	defer func() {
		mu.Lock()
		decoders = old
		mu.Unlock()
	}()

	Register(testDecoder{
		format: "test",
		info: FormatInfo{
			Description: "test format",
			Extensions:  []string{".tst"},
		},
	})
	Register(testDecoder{format: "fallback"})

	infos := RegisteredFormatInfos()
	if len(infos) != 2 {
		t.Fatalf("len = %d", len(infos))
	}
	if infos[0].Format != "test" {
		t.Fatalf("first format = %q", infos[0].Format)
	}
	if infos[0].Description != "test format" {
		t.Fatalf("description = %q", infos[0].Description)
	}
	if len(infos[0].Extensions) != 1 || infos[0].Extensions[0] != ".tst" {
		t.Fatalf("extensions = %#v", infos[0].Extensions)
	}
	if infos[1].Format != "fallback" {
		t.Fatalf("fallback format = %q", infos[1].Format)
	}
}
