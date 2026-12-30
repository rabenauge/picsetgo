package main

import (
	"crypto/sha256"
	"fmt"
	"runtime"
	"slices"
	"strconv"

	"github.com/rabenauge/picsetgo"
)

// Read counters outside the decoder. Allocation counts include Go runtime
// activity on this process, so the memory driver runs without native workers.
func (b *benchmark) memoryRow(suite, format string, data []byte) error {
	warm, err := picsetgo.DecodeWithLimits(data, picsetgo.DecodeLimits{})
	if err != nil {
		return err
	}
	size := warm.Bounds().Size()
	frames := max(1, len(warm.Frames))
	allocated, counts := make([]uint64, b.runs), make([]uint64, b.runs)
	var before, after runtime.MemStats
	for i := range b.runs {
		runtime.ReadMemStats(&before)
		img, err := picsetgo.DecodeWithLimits(data, picsetgo.DecodeLimits{})
		runtime.ReadMemStats(&after)
		if err != nil {
			return err
		}
		runtime.KeepAlive(img)
		allocated[i] = after.TotalAlloc - before.TotalAlloc
		counts[i] = after.Mallocs - before.Mallocs
	}
	slices.Sort(allocated)
	slices.Sort(counts)
	row := []string{suite, format, fmt.Sprintf("%x", sha256.Sum256(data)),
		strconv.Itoa(len(data)), strconv.Itoa(size.X), strconv.Itoa(size.Y), strconv.Itoa(frames),
		strconv.FormatUint(allocated[b.runs/2], 10), strconv.FormatUint(counts[b.runs/2], 10)}
	if b.peak {
		rss, err := peakRSS(data)
		if err != nil {
			return err
		}
		row = append(row, rss)
	}
	return b.out.Write(row)
}
