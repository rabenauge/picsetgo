//go:build ignore

// Measure in-memory full and preview decodes on fixtures collected by
// decoder-corpus.py. Use a single worker for process-wide allocation deltas.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
)

type sample struct {
	ns, bytes, allocs uint64
}

func percentile(values []uint64, pct int) uint64 {
	slices.Sort(values)
	return values[(len(values)*pct-1)/100]
}

func stats(samples []sample, pct int) sample {
	var ns, bytes, allocs []uint64
	for _, s := range samples {
		ns = append(ns, s.ns)
		bytes = append(bytes, s.bytes)
		allocs = append(allocs, s.allocs)
	}
	return sample{percentile(ns, pct), percentile(bytes, pct), percentile(allocs, pct)}
}

func measure(decode func() (*picsetgo.Image, error), runs int) (sample, error) {
	if _, err := decode(); err != nil {
		return sample{}, err
	}
	samples := make([]sample, runs)
	for i := range samples {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()
		img, err := decode()
		elapsed := time.Since(start)
		if err != nil {
			return sample{}, err
		}
		runtime.ReadMemStats(&after)
		runtime.KeepAlive(img)
		samples[i] = sample{uint64(elapsed), after.TotalAlloc - before.TotalAlloc, after.Mallocs - before.Mallocs}
	}
	return stats(samples, 50), nil
}

func main() {
	runs := flag.Int("runs", 5, "measured calls per input and path")
	flag.Parse()
	if flag.NArg() != 1 || *runs < 1 {
		panic("expected a fixture directory and positive -runs")
	}
	runtime.GOMAXPROCS(1)
	files, err := os.ReadDir(flag.Arg(0))
	if err != nil {
		panic(err)
	}
	type result struct{ full, preview []sample }
	byKey := map[string]*result{}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(flag.Arg(0), f.Name()))
		if err != nil {
			panic(err)
		}
		info, err := picsetgo.Identify(b)
		if err != nil {
			panic(fmt.Errorf("%s: %w", f.Name(), err))
		}
		r := byKey[info.Format]
		if r == nil {
			r = &result{}
			byKey[info.Format] = r
		}
		full, err := measure(func() (*picsetgo.Image, error) { return picsetgo.DecodeWithLimits(b, picsetgo.DecodeLimits{}) }, *runs)
		if err != nil {
			panic(fmt.Errorf("%s full %s: %w", info.Format, f.Name(), err))
		}
		preview, err := measure(func() (*picsetgo.Image, error) {
			return picsetgo.DecodePreviewBytes(context.Background(), b, picsetgo.PreviewOptions{MaxWidth: 256, MaxHeight: 256})
		}, *runs)
		if err != nil {
			panic(fmt.Errorf("%s preview %s: %w", info.Format, f.Name(), err))
		}
		r.full = append(r.full, full)
		r.preview = append(r.preview, preview)
	}
	fmt.Println("format\tinputs\tfull_ns_p50\tfull_ns_p95\tfull_bytes_p50\tfull_bytes_p95\tfull_allocs_p50\tpreview_ns_p50\tpreview_ns_p95\tpreview_bytes_p50\tpreview_bytes_p95\tpreview_allocs_p50")
	for _, f := range picsetgo.RegisteredCodecCapabilities() {
		if f.Decoder == nil {
			continue
		}
		r := byKey[f.Format]
		if r == nil {
			panic("missing decoder " + f.Format)
		}
		fmt.Printf("%s\t%d", f.Format, len(r.full))
		for _, samples := range [][]sample{r.full, r.preview} {
			med, high := stats(samples, 50), stats(samples, 95)
			fmt.Printf("\t%d\t%d\t%d\t%d\t%d", med.ns, high.ns, med.bytes, high.bytes, med.allocs)
		}
		fmt.Println()
	}
}
