package cameraraw

import (
	"bytes"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	"context"
	"testing"
)

// All paths use the same camera file, with 570-pixel and 160-pixel previews.
// The offline fixture preserves the directories and zeroes the sensor payload.
func BenchmarkCameraNikonD2H(b *testing.B) {
	data := testfixture.ReadGzip(b, "../../testimgs/cameraraw/nikon-d2h.nef.gz", 3236017)
	for _, op := range []string{"metadata", "thumbnail", "decode"} {
		b.Run(op, func(b *testing.B) {
			var err error
			var n int64
			b.ReportAllocs()
			for b.Loop() {
				r := &benchSource{Reader: bytes.NewReader(data)}
				switch op {
				case "metadata":
					_, err = DecodeMetadata(r)
				case "thumbnail":
					_, err = DecodeThumbnail(r)
				default:
					_, err = Decode(r)
				}
				if err != nil {
					b.Fatal(err)
				}
				n += int64(r.read)
			}
			b.ReportMetric(float64(n)/float64(b.N), "read-B/op")
		})
	}
}

type benchSource struct {
	*bytes.Reader
	read int
}

func (r *benchSource) ReadAt(buf []byte, off int64) (int, error) {
	n, e := r.Reader.ReadAt(buf, off)
	r.read += n
	return n, e
}

// Both JPEG headers are valid; the preferred image is truncated within its
// entropy data, exercising decode-time fallback to the smaller candidate.
func BenchmarkCameraPreviewFallback(b *testing.B) {
	small, large := sampleJPEG(160, 120), sampleJPEG(640, 480)
	large = large[:len(large)/2]
	combined := append(bytes.Clone(large), small...)
	var total int64
	b.ReportAllocs()
	for b.Loop() {
		r := &benchSource{Reader: bytes.NewReader(combined)}
		s, err := newSource(context.Background(), r, int64(len(combined)))
		if err != nil {
			b.Fatal(err)
		}
		d := &document{format: "dng", candidates: []candidate{{kind: "jpeg", length: int64(len(large))}, {kind: "jpeg", offset: int64(len(large)), length: int64(len(small))}}}
		got, err := loadPreview(s, d, request{})
		if err != nil || got.Bounds().Dx() != 160 || len(got.Warnings) == 0 {
			b.Fatal("fallback: ", err)
		}
		total += int64(r.read)
	}
	b.ReportMetric(float64(total)/float64(b.N), "read-B/op")
}
