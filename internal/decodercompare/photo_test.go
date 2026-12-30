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
