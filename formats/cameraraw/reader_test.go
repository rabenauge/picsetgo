package cameraraw

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"
	"testing"

	"github.com/rabenauge/picsetgo"
)

// A seek-only stream fails if any caller enters the large sensor data range.
type sensorGuard struct {
	r      *bytes.Reader
	sensor int64
	read   int
}

func (g *sensorGuard) Seek(off int64, whence int) (int64, error) { return g.r.Seek(off, whence) }
func (g *sensorGuard) Read(buf []byte) (int, error) {
	pos, _ := g.r.Seek(0, io.SeekCurrent)
	if pos+int64(len(buf)) > g.sensor {
		return 0, fmt.Errorf("read sensor bytes at %d", pos)
	}
	n, err := g.r.Read(buf)
	g.read += n
	return n, err
}

func rafWithSensor(w, h, tail int) ([]byte, int64) {
	p := sampleJPEG(w, h)
	b := make([]byte, 108+len(p)+tail)
	copy(b, "FUJIFILMCCD-RAW ")
	copy(b[108:], p)
	binary.BigEndian.PutUint32(b[84:], 108)
	binary.BigEndian.PutUint32(b[88:], uint32(len(p)))
	binary.BigEndian.PutUint32(b[100:], uint32(108+len(p)))
	binary.BigEndian.PutUint32(b[104:], uint32(tail))
	return b, int64(108 + len(p))
}

func TestSeekOnlySkipsRAFSensor(t *testing.T) {
	b, end := rafWithSensor(5, 3, 2<<20)
	r := &sensorGuard{r: bytes.NewReader(append([]byte("pref"), b...)), sensor: end + 4}
	r.Seek(4, io.SeekStart)
	img, err := picsetgo.DecodeReader(r)
	if err != nil || img.Format != "cameraraw" || img.Bounds().Dy() != 3 || r.read >= 1<<20 {
		t.Fatalf("%v read=%d error=%v", img, r.read, err)
	}
}

func TestReaderModesAndCancellation(t *testing.T) {
	b, _ := rafWithSensor(5, 3, 16)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := DecodeContext(ctx, bytes.NewReader(b)); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			img, e := picsetgo.DecodeReader(bytes.NewBuffer(b))
			if e != nil || img.Meta["embeddedPreview"] != true || img.Meta["rawFormat"] != "raf" {
				t.Errorf("stream decode: %v", e)
			}
		})
	}
	wg.Wait()
	for _, decode := range []func([]byte) (*picsetgo.Image, error){picsetgo.Decode, picsetgo.DecodeBySignature, func(b []byte) (*picsetgo.Image, error) { return picsetgo.DecodeReader(bytes.NewReader(b)) }} {
		_, err := decode(b[:16])
		var de *picsetgo.DecodeError
		if !errors.As(err, &de) || de.Format != "cameraraw" {
			t.Fatalf("truncated RAW: %v", err)
		}
	}
}
func FuzzCameraContainers(f *testing.F) {
	b, _ := rafWithSensor(3, 3, 16)
	f.Add(b)
	f.Add([]byte("II*\x00\x08\x00\x00\x00\x00\x00\x00\x00\x00\x00"))
	f.Add([]byte("\x00\x00\x00\x18ftypcrx "))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1<<18 {
			return
		}
		DecodeMetadata(bytes.NewReader(b))
	})
}

func BenchmarkCameraRAW(b *testing.B) {
	data, end := rafWithSensor(1024, 768, 8<<20)
	for _, op := range []string{"identify", "metadata", "thumbnail", "decode"} {
		b.Run(op, func(b *testing.B) {
			var total int64
			b.ReportAllocs()
			for b.Loop() {
				g := &sensorGuard{r: bytes.NewReader(data), sensor: end}
				var err error
				switch op {
				case "identify":
					var s *source
					s, err = openSource(context.Background(), g)
					if err == nil {
						_, err = identifyOther(s)
					}
				case "metadata":
					_, err = DecodeMetadata(g)
				case "thumbnail":
					_, err = DecodeThumbnail(g)
				default:
					_, err = Decode(g)
				}
				if err != nil {
					b.Fatal(err)
				}
				total += int64(g.read)
			}
			b.ReportMetric(float64(total)/float64(b.N), "read-B/op")
		})
	}
}
