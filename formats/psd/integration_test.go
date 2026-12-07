package psd_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/adapters/wails3"
	"github.com/rabenauge/picsetgo/formats/psd"
)

type seekCounter struct {
	*bytes.Reader
	n int
}

func (c *seekCounter) Read(p []byte) (int, error) {
	n, err := c.Reader.Read(p)
	c.n += n
	return n, err
}

// Records and pixels inside the opaque layer block are deliberately skipped.
func layerDocument(payload []byte, layers int, blockBytes int) []byte {
	d := document(1, 4, 8, 3, 0, payload)
	info := make([]byte, blockBytes)
	binary.BigEndian.PutUint16(info, uint16(int16(layers)))
	block := binary.BigEndian.AppendUint32(nil, uint32(len(info)))
	block = append(block, info...)
	block = binary.BigEndian.AppendUint32(block, 0)
	b := binary.BigEndian.AppendUint32(bytes.Clone(d[:34]), uint32(len(block)))
	b = append(b, block...)
	return append(b, d[46:]...)
}

func TestLayerSummaryAndSeek(t *testing.T) {
	raw := layerDocument([]byte{22, 33, 44, 255}, -1500, 1<<20)
	r := &seekCounter{Reader: bytes.NewReader(raw)}
	got, err := picsetgo.DecodeReader(r)
	if err != nil {
		t.Fatal(err)
	}
	if r.n > 256 || got.Meta["layerCount"] != 1500 || got.Meta["transparency"] != true || got.Meta["transparencyChannel"] != 3 {
		t.Fatalf("reads=%d meta=%v", r.n, got.Meta)
	}
	for _, src := range []io.Reader{bytes.NewBuffer(raw), bytes.NewReader(raw)} {
		cfg, name, err := image.DecodeConfig(src)
		if err != nil || name != "psd" || cfg.Width != 1 {
			t.Fatalf("config %v %q %v", cfg, name, err)
		}
	}
	img, name, err := image.Decode(bytes.NewBuffer(raw))
	if err != nil || name != "psd" || img.At(0, 0) != got.At(0, 0) {
		t.Fatalf("standard decoder %q %v", name, err)
	}
	p := filepath.Join(t.TempDir(), "misnamed.bin")
	if err = os.WriteFile(p, raw, 0600); err != nil {
		t.Fatal(err)
	}
	file, err := picsetgo.DecodeFile(p)
	if err != nil || file.At(0, 0) != got.At(0, 0) {
		t.Fatalf("file decode: %v", err)
	}
	url, err := (wails3.GfxService{}).LoadImage(p)
	if err != nil || len(url) < len("data:image/png;base64,") {
		t.Fatalf("Wails import: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := psd.DecodeContext(ctx, bytes.NewReader(raw)); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
}

func TestBoundsAndErrors(t *testing.T) {
	normal := document(2, 1, 16, 1, 0, []byte{0xab, 0xcd})
	for i := range len(normal) {
		if _, err := psd.Decode(bytes.NewReader(normal[:i])); err == nil {
			t.Fatalf("accepted prefix %d", i)
		}
	}
	for _, mutate := range []func([]byte){
		func(d []byte) { binary.BigEndian.PutUint64(d[34:], 1<<40) },
		func(d []byte) { binary.BigEndian.PutUint16(d[12:], 57) },
		func(d []byte) { binary.BigEndian.PutUint32(d[18:], 0xffffffff) },
		func(d []byte) { binary.BigEndian.PutUint32(d[14:], 10000); binary.BigEndian.PutUint32(d[18:], 10001) },
		func(d []byte) { d[6] = 1 },
	} {
		d := bytes.Clone(normal)
		mutate(d)
		if _, err := psd.Decode(bytes.NewReader(d)); err == nil {
			t.Fatal("accepted invalid header")
		}
	}
	c := bytes.NewReader(normal)
	if _, claimed, err := (psd.Decoder{}).DecodeReaderAt(c, 1<<40); !claimed || !errors.Is(err, picsetgo.ErrInputTooLarge) {
		t.Fatalf("ReaderAt claimed=%v, %v", claimed, err)
	}
	for _, r := range []io.Reader{badReader{}, nil} {
		if _, err := psd.Decode(r); err == nil {
			t.Fatal("accepted broken reader")
		}
	}
	if _, err := psd.Decode(bytes.NewReader(normal[:len(normal)-4])); !errors.Is(err, psd.ErrNoComposite) {
		t.Fatalf("missing composite: %v", err)
	}
}

type badReader struct{}

func (badReader) Read([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestParallelComposite(t *testing.T) {
	data := document(1, 1, 8, 1, 0, []byte{9})
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			_, err := picsetgo.Decode(data)
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
}

func FuzzDocument(f *testing.F) {
	f.Add(document(1, 3, 8, 3, 0, []byte{1, 2, 3}))
	f.Add(document(2, 1, 16, 1, 1, []byte{0, 0, 0, 3, 1, 0, 1}))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<20 {
			return
		}
		_, _ = psd.DecodeConfig(bytes.NewReader(data))
		_, _ = psd.DecodeThumbnail(bytes.NewReader(data))
		// Limit the per-worker cost of *valid* dimension mutations during
		// fuzzing; production limit boundaries are exercised separately.
		if len(data) >= 26 && binary.BigEndian.Uint32(data[14:]) <= 64 && binary.BigEndian.Uint32(data[18:]) <= 64 {
			_, _ = psd.Decode(bytes.NewBuffer(data))
		}
	})
}

func TestLayerPaddingWithoutGlobalMask(t *testing.T) {
	// Some writers end after the layer info with two alignment bytes.
	raw := layerDocument([]byte{22, 33, 44, 255}, 1, 36)
	n := int(binary.BigEndian.Uint32(raw[34:]))
	end := 38 + n
	raw = append(raw[:end-2], raw[end:]...)
	binary.BigEndian.PutUint32(raw[34:], uint32(n-2))
	if _, err := psd.Decode(bytes.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	raw[end-3] = 9
	if _, err := psd.Decode(bytes.NewReader(raw)); err == nil {
		t.Fatal("accepted nonzero layer padding")
	}
}

func TestCompositeFromPipe(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("WebAssembly has no operating system pipe")
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, err = w.Write(document(1, 1, 8, 1, 0, []byte{44})); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := psd.Decode(r); err != nil {
		t.Fatal(err)
	}
}

func TestRegistryPreservesReadSeeker(t *testing.T) {
	r := &seekCounter{Reader: bytes.NewReader(layerDocument([]byte{22, 33, 44, 255}, 1, 1<<20))}
	_, err := picsetgo.DecodeReader(struct{ io.ReadSeeker }{r})
	if err != nil || r.n > 256 {
		t.Fatalf("ReadSeeker read %d bytes: %v", r.n, err)
	}
}

func TestIndependentPSDFixtures(t *testing.T) {
	for _, ext := range []string{"psd", "psb"} {
		img, err := picsetgo.DecodeFile(filepath.Join("..", "..", "testimgs", "psd", "swatches."+ext))
		if err != nil {
			t.Fatal(err)
		}
		for y := range 2 {
			for x := range 3 {
				want := color.NRGBA64{R: uint16(x*10001 + y*503), G: uint16(y*21123 + x*107), B: uint16((x + y) * 9001), A: 65535}
				if got := img.At(x, y); got != want {
					t.Fatalf("%s (%d,%d) = %v, want %v", ext, x, y, got, want)
				}
			}
		}
	}
}

func TestExplicitCompositeAlphaAfterSpot(t *testing.T) {
	doc := document(1, 5, 8, 3, 0, []byte{193, 81, 19, 3, 255})
	ids := []byte("8BIM\x04\x1d\x00\x00\x00\x00\x00\x08\x00\x00\x00\x01\x00\x00\x00\x00")
	data := binary.BigEndian.AppendUint32(bytes.Clone(doc[:30]), uint32(len(ids)))
	data = append(data, ids...)
	data = append(data, doc[34:]...)
	img, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Meta["transparencyChannel"] != 4 || img.At(0, 0) != (color.NRGBA{193, 81, 19, 255}) {
		t.Fatalf("metadata %v, pixel %v", img.Meta, img.At(0, 0))
	}
}

func TestAggregateAllocationLimit(t *testing.T) {
	d := document(1, 3, 16, 3, 2, nil)
	binary.BigEndian.PutUint32(d[14:], 7000)
	binary.BigEndian.PutUint32(d[18:], 7000)
	// 294 MB of inflated planes plus a 392 MB output. Each fits alone.
	_, err := psd.Decode(bytes.NewReader(d))
	if err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("expected workspace limit, got %v", err)
	}
}
