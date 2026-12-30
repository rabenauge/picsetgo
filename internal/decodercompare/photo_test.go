package main

import (
	"fmt"
	"image"
	"testing"

	"github.com/rabenauge/picsetgo"
)

// Use the same input bytes and API as the comparison without native workers.
func BenchmarkPhoto(b *testing.B) {
	err := eachPhoto("../..", func(format string, size image.Point, data []byte) error {
		b.Run(fmt.Sprintf("%s/%dx%d", format, size.X, size.Y), func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))
			for b.Loop() {
				if _, err := picsetgo.DecodeWithLimits(data, picsetgo.DecodeLimits{}); err != nil {
					b.Fatal(err)
				}
			}
		})
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
}

// BenchmarkConcurrentJPEG2000 measures throughput when independent callers
// decode the same photo. Set -cpu to the number of concurrent requests.
func BenchmarkConcurrentJPEG2000(b *testing.B) {
	err := eachPhoto("../..", func(format string, _ image.Point, data []byte) error {
		if format != "jp2" && format != "j2k" {
			return nil
		}
		b.Run(format, func(b *testing.B) {
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					if _, err := picsetgo.DecodeWithLimits(data, picsetgo.DecodeLimits{}); err != nil {
						b.Error(err)
						return
					}
				}
			})
		})
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
}
