//go:build cgo

package jpegpreview

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestProgressiveCoefficientBudgetUsesSourceSampling(t *testing.T) {
	header := fixture(t, "progressive.jpg")
	frame := bytes.Index(header, []byte{0xff, 0xc2})
	if frame < 0 {
		t.Fatal("missing progressive frame")
	}
	// A 120 MP 4:2:0 frame needs at least 360 MB of coefficients, even
	// when asking for just one output pixel. Reject it at header time.
	binary.BigEndian.PutUint16(header[frame+5:], 10000)
	binary.BigEndian.PutUint16(header[frame+7:], 12000)
	if _, err := Decode(t.Context(), header, 1); err == nil || !strings.Contains(err.Error(), "coefficient budget") {
		t.Fatalf("over-budget frame: %v", err)
	}
}

func TestSequentialComponentScans(t *testing.T) {
	for _, file := range []string{"separate.jpg", "grouped.jpg"} {
		t.Run(file, func(t *testing.T) {
			data := fixture(t, file)
			out, err := Decode(t.Context(), data, 8)
			if err != nil {
				t.Fatal(err)
			}
			if out.Bounds() != image.Rect(0, 0, 8, 6) {
				t.Fatalf("reduced bounds %v", out.Bounds())
			}
			left, right := out.NRGBAAt(1, 3), out.NRGBAAt(6, 3)
			if left.R < 200 || left.B > 40 || right.B < 190 || right.R > 40 || left.A != 255 || right.A != 255 {
				t.Fatalf("incomplete color components: %v, %v", left, right)
			}
			last := bytes.LastIndex(data, []byte{0xff, 0xda})
			if last <= bytes.Index(data, []byte{0xff, 0xda}) {
				t.Fatal("expected multiple scans")
			}
			missing := append(bytes.Clone(data[:last]), 0xff, 0xd9)
			repeated := append(bytes.Clone(data[:len(data)-2]), data[last:]...)
			for _, bad := range [][]byte{missing, repeated, data[:len(data)-2]} {
				if got, err := Decode(t.Context(), bad, 8); err == nil || got != nil {
					t.Fatal("published incomplete or repeated component data")
				}
			}
		})
	}
}

func TestSequentialCoefficientBudget(t *testing.T) {
	data := fixture(t, "separate.jpg")
	frame := bytes.Index(data, []byte{0xff, 0xc0})
	if frame < 0 {
		t.Fatal("expected baseline frame")
	}
	binary.BigEndian.PutUint16(data[frame+5:], 10000)
	binary.BigEndian.PutUint16(data[frame+7:], 12000)
	if _, err := Decode(t.Context(), data, 1); err == nil || !strings.Contains(err.Error(), "coefficient budget") {
		t.Fatalf("over-budget sequential frame: %v", err)
	}
}

func TestProgressiveScanLimitAndFinalDetails(t *testing.T) {
	data := fixture(t, "progressive-65-scans.jpg")
	if _, err := jpeg.Decode(bytes.NewReader(data)); err != nil {
		t.Fatalf("invalid scan fixture: %v", err)
	}
	if _, err := Decode(t.Context(), data, 8); err == nil || !strings.Contains(err.Error(), "64-scan") {
		t.Fatalf("over-budget scan count: %v", err)
	}
	// The first 64 scans contain the DC and all 63 AC bands. End the
	// file there, immediately before the optional final DC refinement.
	last := bytes.LastIndex(data, []byte{0xff, 0xda})
	if last < 0 {
		t.Fatal("missing start of scan")
	}
	data = append(data[:last], 0xff, 0xd9)
	out, err := Decode(t.Context(), data, 8)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			r, _, _, _ := ref.At(x, y).RGBA()
			delta := int(out.NRGBAAt(x, y).R) - int(r>>8)
			if delta < -3 || delta > 3 {
				t.Fatalf("incomplete checkerboard at (%d, %d): delta %d", x, y, delta)
			}
		}
	}
}

// Allow the test to pause a real multi-scan decode after its first input
// batch, while libjpeg owns the coefficient arrays.
type scanPauseContext struct {
	context.Context
	checks int
	active chan struct{}
	resume chan struct{}
}

func (c *scanPauseContext) Err() error {
	if len(coefficientSlot) != 0 {
		c.checks++
		if c.checks == 3 {
			close(c.active)
			<-c.resume
		}
	}
	return c.Context.Err()
}

func TestProgressiveCancellationReleasesCoefficientStorage(t *testing.T) {
	checkScanCancellation(t, "progressive.jpg", "separate.jpg")
}

func TestSequentialCancellationReleasesCoefficientStorage(t *testing.T) {
	checkScanCancellation(t, "separate.jpg", "progressive.jpg")
}

func checkScanCancellation(t *testing.T, active, waiting string) {
	t.Helper()
	data, queued := fixture(t, active), fixture(t, waiting)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	pause := &scanPauseContext{Context: ctx, active: make(chan struct{}), resume: make(chan struct{})}
	resume := sync.OnceFunc(func() { close(pause.resume) })
	defer resume()
	done := make(chan error, 1)
	go func() {
		_, err := Decode(pause, data, 8)
		done <- err
	}()
	select {
	case <-pause.active:
	case err := <-done:
		t.Fatalf("first preview ended before scan cancellation: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("first preview never reached the scan loop")
	}
	wait, stop := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer stop()
	if _, err := Decode(wait, queued, 8); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("queued %s preview: %v", waiting, err)
	}
	var sequential bytes.Buffer
	if err := jpeg.Encode(&sequential, image.NewGray(image.Rect(0, 0, 8, 8)), nil); err != nil {
		t.Fatal(err)
	}
	control, finish := context.WithTimeout(t.Context(), 3*time.Second)
	defer finish()
	if _, err := Decode(control, sequential.Bytes(), 8); err != nil {
		t.Fatalf("unrelated sequential preview: %v", err)
	}
	cancel()
	resume()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("active %s preview: %v", active, err)
	}
	if _, err := Decode(control, queued, 8); err != nil {
		t.Fatalf("subsequent %s preview: %v", waiting, err)
	}
}
