package nativeexport_test

import (
	"bytes"
	"image/color"
	"io"
	"testing"

	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

type mapWriter map[string]int

func (mapWriter) Write(p []byte) (int, error) { return len(p), nil }

type sliceWriter []byte

func (sliceWriter) Write(p []byte) (int, error) { return len(p), nil }

type funcWriter func([]byte) (int, error)

func (w funcWriter) Write(p []byte) (int, error) { return w(p) }

type chanWriter chan []byte

func (chanWriter) Write(p []byte) (int, error) { return len(p), nil }

func TestNilWriter(t *testing.T) {
	// A nested interface retains its concrete dynamic type when passed onward.
	var wrapped io.ReadWriter = (*bytes.Buffer)(nil)
	for _, tt := range []struct {
		name string
		w    io.Writer
		want bool
	}{
		{"nil-interface", nil, true},
		{"nil-pointer", (*bytes.Buffer)(nil), true},
		{"nil-map", mapWriter(nil), true},
		{"nil-slice", sliceWriter(nil), true},
		{"nil-func", funcWriter(nil), true},
		{"nil-chan", chanWriter(nil), true},
		{"wrapped-nil-pointer", wrapped, true},
		{"empty-pointer", &bytes.Buffer{}, false},
		{"empty-map", mapWriter{}, false},
		{"empty-slice", sliceWriter{}, false},
		{"func", funcWriter(func(p []byte) (int, error) { return len(p), nil }), false},
		{"empty-chan", make(chanWriter), false},
		{"value", io.Discard, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := nativeexport.NilWriter(tt.w); got != tt.want {
				t.Fatalf("NilWriter(%T) = %v, want %v", tt.w, got, tt.want)
			}
		})
	}
}

func TestColor8OpaqueAllocation(t *testing.T) {
	var c color.Color = color.RGBA{R: 17, G: 24, B: 45, A: 255}
	if n := testing.AllocsPerRun(100, func() {
		got, ok := nativeexport.Color8(c)
		if !ok || got != (color.NRGBA{R: 17, G: 24, B: 45, A: 255}) {
			t.Fatalf("opaque conversion: %v, %v", got, ok)
		}
	}); n != 0 {
		t.Fatalf("opaque conversion allocated %g times", n)
	}
}
