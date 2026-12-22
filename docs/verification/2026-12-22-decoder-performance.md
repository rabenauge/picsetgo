# Decoder performance, 2026-12-22

All 66 registered decoders, including optional HEIC, completed full and
preview reads on [2,860 inputs](2026-12-22-decoder-performance.tsv).
The samples vary in size, complexity and count. Compare the two paths for
one format, or repeat the run against the same directory after a change.

## Findings

- **Small previews can cost more than decoding.** For the 27 Koala files,
  median full decoding took 36 µs and 22 allocations. The 256 × 160
  preview took 2.28 ms and 81,944 allocations. Art Studio and Doodle
  showed similar behavior. A separate allocation profile on
  `testimgs/koala/rabenauge.koa` attributed over 99% of sampled objects
  to `image/color.nrgbaModel` while the scaler wrote the destination.
  The same image needed 18 allocations at full width, 81,940 at width
  256 and 20,500 at width 128. Test a specialized opaque destination
  against exact output pixels before changing the common scaler.
- **JPEG XL had the largest measured p95.** Among six inputs, the slowest
  full read used 87.6 ms and the highest allocation total was 34.8 MiB.
  The preview reached 90.2 ms and 36.1 MiB. A smaller output box alone
  did not avoid the expensive decode. With six samples p95 is the maximum.
- **Still previews helped IFF ANIM.** Across 45 inputs, median allocations
  dropped from 7,552 to 4,384 bytes. The p95 fell from 102,552 to 28,976
  bytes. Use the preview API when only a still is needed.
- **Small samples limit generalization.** BLP, Camera RAW and TPL each
  have one input. For HEIC the four samples used a native library. Go
  allocation totals exclude that library's memory.

## Reproduce

The reference run used Go 1.27.4, Linux amd64, a Ryzen 7 7730U and
libheif 1.23.7. From the repository root with the native development
dependencies installed, choose a new directory for the fixtures.

```sh
work=$(mktemp -d)
python3 scripts/decoder-corpus.py "$work/inputs" -tags=libheif
go run -tags=libheif ./scripts/decoder-performance.go "$work/inputs" > "$work/results.tsv"
```

The [collector](../../scripts/decoder-corpus.py) uses a temporary Go overlay
to retain successful byte-decoder inputs up to 8 MiB, deduplicated by
SHA-256. It adds a two-level indexed BLP2 fixture modeled on the BLP
package test. The tests can generate different bytes between runs. Keep
the same input directory for comparisons.

The [measurement program](../../scripts/decoder-performance.go) runs without
the overlay and groups samples by `Identify`. It sets `GOMAXPROCS=1` and
warms up each path once per input, then records five calls to
`DecodeWithLimits` with default limits and five to `DecodePreviewBytes`
with a 256 × 256 box. Each input contributes its median per metric.
Columns give nearest-rank p50 and p95 across inputs, in nanoseconds,
cumulative Go heap bytes and allocation counts per call. The program fails
on a decode error or missing registered decoder.

Input bytes are already in memory. Timing includes registry selection,
decoding, any preview reduction and any GC pauses during the call. The
`runtime.MemStats` deltas are process-wide. File I/O, peak resident memory,
native allocations and parallel throughput are outside this measurement.
See the [decoder limit audit](2026-12-21-decoder-limits.md) for budget checks.
