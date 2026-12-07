package psd_test

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"testing"

	"github.com/rabenauge/picsetgo/formats/psd"
)

// Original opaque RGB fixtures, generated in memory outside the timed loop.
// Zero deltas and zero samples are identical for the prediction fixtures.
func benchmarkDocument(version, side, depth, compression int) []byte {
	const channels = 3
	raw := make([]byte, side*side*channels*(depth/8))
	payload := raw
	switch compression {
	case 1:
		var table, runs []byte
		for range side * channels {
			before := len(runs)
			for left := side * (depth / 8); left > 0; {
				n := min(128, left)
				if n == 1 {
					runs = append(runs, 0, 0)
				} else {
					runs = append(runs, byte(257-n), 0)
				}
				left -= n
			}
			if version == 1 {
				table = binary.BigEndian.AppendUint16(table, uint16(len(runs)-before))
			} else {
				table = binary.BigEndian.AppendUint32(table, uint32(len(runs)-before))
			}
		}
		payload = append(table, runs...)
	case 2, 3:
		var buf bytes.Buffer
		w := zlib.NewWriter(&buf)
		_, _ = w.Write(raw)
		_ = w.Close()
		payload = buf.Bytes()
	}
	data := document(uint16(version), channels, uint16(depth), 3, uint16(compression), payload)
	binary.BigEndian.PutUint32(data[14:], uint32(side))
	binary.BigEndian.PutUint32(data[18:], uint32(side))
	return data
}

func BenchmarkDocument(b *testing.B) {
	for _, tc := range []struct {
		name                              string
		version, side, depth, compression int
	}{
		{"small-raw", 1, 16, 8, 0}, {"large-raw", 1, 1024, 8, 0}, {"psb-rle16", 2, 256, 16, 1},
		{"zip", 1, 256, 8, 2}, {"predicted16", 1, 256, 16, 3}, {"predicted-hdr", 2, 256, 32, 3},
	} {
		data := benchmarkDocument(tc.version, tc.side, tc.depth, tc.compression)
		b.Run(tc.name, func(b *testing.B) {
			var reads int64
			b.ReportAllocs()
			for b.Loop() {
				r := &seekCounter{Reader: bytes.NewReader(data)}
				if _, err := psd.Decode(r); err != nil {
					b.Fatal(err)
				}
				reads += int64(r.n)
			}
			b.ReportMetric(float64(reads)/float64(b.N), "read-B/op")
		})
	}
	data := benchmarkDocument(1, 1024, 8, 0)
	b.Run("config", func(b *testing.B) {
		var reads int64
		b.ReportAllocs()
		for b.Loop() {
			r := &seekCounter{Reader: bytes.NewReader(data)}
			if _, err := psd.DecodeConfig(r); err != nil {
				b.Fatal(err)
			}
			reads += int64(r.n)
		}
		b.ReportMetric(float64(reads)/float64(b.N), "read-B/op")
	})
}
