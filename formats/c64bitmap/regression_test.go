package c64bitmap

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"runtime"
	"strings"
	"testing"
	"unsafe"
)

type cancelWriter struct{ cancel context.CancelFunc }

func (w cancelWriter) Write(p []byte) (int, error) { w.cancel(); return len(p), nil }

type functionWriter func([]byte) (int, error)

func (w functionWriter) Write(p []byte) (int, error) { return w(p) }

func TestBitmapEncoderWriterBoundaries(t *testing.T) {
	r := Raster{Mode: "hires-bitmap", Width: 320, Height: 200, Indices: make([]byte, 64000), Palette: make([]color.NRGBA, 16)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := EncodeContext(ctx, cancelWriter{cancel}, r, "c64.raw"); !errors.Is(err, context.Canceled) {
		t.Errorf("successful write swallowed cancellation: %v", err)
	}
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("typed nil writer panicked: %v", r)
			}
		}()
		var w functionWriter
		if err := EncodeContext(context.Background(), w, r, "c64.raw"); err == nil {
			t.Error("typed nil writer accepted")
		}
	}()
}

func TestBitmapRejectsPaletteBeforeCopying(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	palette := make([]color.NRGBA, 1<<20)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := ConvertContext(context.Background(), img, Options{Mode: "hires-bitmap", Palette: palette})
	runtime.ReadMemStats(&after)
	if err == nil {
		t.Fatal("oversized palette accepted")
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 1<<20 {
		t.Fatalf("invalid palette was copied before validation: allocated %d bytes", allocated)
	}
}

func TestBitmapRasterOwnsModeString(t *testing.T) {
	backing := strings.Repeat("x", 1<<20) + "hires-bitmap"
	mode := backing[len(backing)-len("hires-bitmap"):]
	img := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	r, err := ConvertContext(context.Background(), img, Options{Mode: mode})
	if err != nil {
		t.Fatal(err)
	}
	if r.Mode != mode || unsafe.StringData(r.Mode) == unsafe.StringData(mode) {
		t.Fatal("owned raster retains caller mode backing")
	}
	var out bytes.Buffer
	if err := EncodeContext(context.Background(), &out, r, "c64.doodle"); err != nil {
		t.Fatal(err)
	}
}
