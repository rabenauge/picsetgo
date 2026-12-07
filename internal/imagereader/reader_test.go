package imagereader_test

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"io"
	"testing"
	"testing/iotest"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

type testDecoder struct {
	t      *testing.T
	decode func([]byte) (*picsetgo.Image, error)
}

func (d testDecoder) Format() string { return "explicit" }
func (d testDecoder) Match([]byte) bool {
	d.t.Fatal("an explicit decoder must not run format detection")
	return false
}
func (d testDecoder) Decode(data []byte) (*picsetgo.Image, error) { return d.decode(data) }

func TestDecodeReadsCompleteStreamAndPreservesResult(t *testing.T) {
	want := &picsetgo.Image{
		Image: image.NewGray(image.Rect(2, 3, 4, 5)), Format: "custom",
		Meta: map[string]any{"source": "test"}, Warnings: []string{"warning"},
	}
	for _, tc := range []struct {
		name string
		wrap func(io.Reader) io.Reader
	}{
		{"one byte at a time", iotest.OneByteReader},
		{"short reads", iotest.HalfReader},
		{"data with EOF", iotest.DataErrReader},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			d := testDecoder{t: t, decode: func(data []byte) (*picsetgo.Image, error) {
				calls++
				if string(data) != "complete input" {
					t.Fatalf("decoder input = %q", data)
				}
				return want, nil
			}}
			got, err := imagereader.Decode(tc.wrap(bytes.NewBufferString("complete input")), d)
			if err != nil || got != want || calls != 1 {
				t.Fatalf("Decode = %v, %v; calls = %d", got, err, calls)
			}
		})
	}
}

func TestDecodeDoesNotWrapAnExistingDecodeError(t *testing.T) {
	cause := errors.New("corrupt payload")
	typed := &picsetgo.DecodeError{Format: "inner", Err: cause}
	for _, want := range []error{typed, fmt.Errorf("context: %w", typed)} {
		d := testDecoder{t: t, decode: func([]byte) (*picsetgo.Image, error) { return nil, want }}
		got, err := imagereader.Decode(bytes.NewReader(nil), d)
		var decoded *picsetgo.DecodeError
		if got != nil || err != want || !errors.Is(err, cause) || !errors.As(err, &decoded) || decoded != typed {
			t.Fatalf("Decode = %v, %v; want original error %v", got, err, want)
		}
	}
}

func TestDecodeWrapsPlainDecoderErrors(t *testing.T) {
	cause := errors.New("invalid pixels")
	d := testDecoder{t: t, decode: func([]byte) (*picsetgo.Image, error) {
		return &picsetgo.Image{}, cause
	}}
	got, err := imagereader.Decode(bytes.NewReader(nil), d)
	var decoded *picsetgo.DecodeError
	if got != nil || !errors.Is(err, cause) || !errors.As(err, &decoded) || decoded.Format != "explicit" || decoded.Err != cause {
		t.Fatalf("Decode = %v, %v; want explicit DecodeError wrapping cause", got, err)
	}
}

type dataErrorReader struct{ err error }

func (r dataErrorReader) Read(p []byte) (int, error) { return copy(p, "partial"), r.err }

func TestDecodeReadFailureDoesNotInvokeDecoder(t *testing.T) {
	cause := errors.New("stream failed")
	d := testDecoder{t: t, decode: func([]byte) (*picsetgo.Image, error) {
		t.Fatal("decoder invoked after read failure")
		return nil, nil
	}}
	got, err := imagereader.Decode(dataErrorReader{cause}, d)
	if got != nil || err != cause {
		t.Fatalf("Decode = %v, %v; want original read error", got, err)
	}
	if got, err := imagereader.Decode(nil, d); got != nil || err == nil {
		t.Fatalf("Decode(nil) = %v, %v", got, err)
	}
}

func TestHeaderLeavesFollowingBytesUnread(t *testing.T) {
	for _, size := range []int{0, 4} {
		source := bytes.NewBufferString("HEADpixels")
		got, err := imagereader.Header(iotest.OneByteReader(source), size)
		if err != nil || string(got) != "HEAD"[:size] || source.String() != "HEADpixels"[size:] {
			t.Fatalf("Header(%d) = %q, %v; remaining = %q", size, got, err, source.String())
		}
	}
}

func TestHeaderErrors(t *testing.T) {
	cause := errors.New("header read failed")
	for _, tc := range []struct {
		name string
		r    io.Reader
		want error
	}{
		{"empty", bytes.NewReader(nil), io.EOF},
		{"truncated", bytes.NewBufferString("abc"), io.ErrUnexpectedEOF},
		{"read error", dataErrorReader{cause}, cause},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := imagereader.Header(tc.r, 8)
			if got != nil || !errors.Is(err, tc.want) {
				t.Fatalf("Header = %q, %v; want %v", got, err, tc.want)
			}
		})
	}
	if got, err := imagereader.Header(nil, 4); got != nil || err == nil {
		t.Fatalf("Header(nil) = %q, %v", got, err)
	}
}
