# Decoder and preview measurements, 2026-12-30

These paired PicSetGo runs use `5fc49cc` as the baseline. The [earlier
comparison with ImageMagick, libvips and Qt](2026-12-30-decoder-history.md)
used a different timing loop and ends at that baseline.

## Full image decoding

Times are milliseconds per image. Allocated bytes and allocation counts
cover the Go heap per call. Native allocations and peak memory are excluded.

| Image | Before (ms) | After (ms) | Time change | Before (B) | After (B) | Allocations |
|---|---:|---:|---:|---:|---:|---:|
| TIFF RGBA8 Deflate, 1920 × 1080 | 13.568 | 6.342 | -53.3% | 25,386,770 | 8,382,439 | 3457 → 66 |
| JPEG baseline, 1920 × 1080 | 6.883 | 5.540 | -19.5% | 3,167,017 | 3,167,027 | 16 → 16 |
| JPEG baseline, 6000 × 4000 | 139.408 | 112.012 | -19.7% | 36,033,320 | 36,033,312 | 17 → 16 |
| JPEG progressive, 3840 × 2160 | 96.529 | 88.544 | -8.3% | 38,916,910 | 38,916,910 | 19 → 19 |
| JPEG progressive, 6000 × 4000 | 235.174 | 230.289 | -2.1% | 112,546,600 | 112,546,600 | 20 → 20 |
| WebP lossless, 1920 × 1080 | 17.542 | 17.604 | +0.4% | 8,318,434 | 8,318,433 | 38 → 38 |
| WebP lossless, 3840 × 2160 | 176.218 | 136.990 | -22.3% | 34,350,264 | 34,481,336 | 601 → 602 |
| HEIC alpha, 3 × 2 | 1.620 | 0.950 | -41.4% | 2,498 | 2,412 | 18 → 17 |
| AVIF, 2 × 1 | 0.112 | 0.112 | 0.0% | 896,712 | 894,224 | 258 → 206 |
| AVIF, 512 × 512 | 0.760 | 0.756 | -0.5% | 3,069,413 | 3,066,897 | 263 → 211 |

- TIFF inflates a single strip directly into the final RGBA8 buffer.
- The 4:2:0 JPEG reader handles four entropy bytes at once where possible
  and resolves common AC coefficients in one lookup.
- The 4K WebP uses a color cache. Wider Huffman lookups cost 128 KiB extra
  on this file. The Full HD sample has no color cache and its time was
  effectively unchanged.
- HEIC and AVIF avoid a duplicate header check. The tiny HEIC sample
  emphasizes container overhead. Its percentage cannot predict photo
  performance. AVIF saved 52 Go allocations on both samples with little
  change in elapsed time.

## JPEG 2000 previews

For `photo-4k.jp2`, a 128 × 128 box produces a 128 × 72 preview.
The median dropped from 3323.710 to 101.360 ms (32.8× as fast).
Go allocations fell from 594,962,685 to 35,407,788 bytes per call.

The [JPEG 2000 reader](../formats/jpeg2000.md) uses a lower wavelet
resolution before final scaling. Relative to the previous preview the
mean absolute difference was 5.51 per 8-bit RGB channel, with a maximum
of 107. Alpha was identical. The JP2 and raw J2K previews matched.
This timing applies only to small previews. Full decoding and `FullSize`
still reconstruct the original raster.

## Method and checks

Linux amd64, Ryzen 7 7730U, logical CPU 3, Go 1.27.5, `GOMAXPROCS=1`,
`-tags=libheif`, libheif 1.23.7. Each binary warmed up once per input,
then timed individual calls on in-memory bytes for at least 400 ms and
at least three calls. The table reports medians of five paired passes
with alternating binary order. Previews used three paired passes. Small
differences of a few percent may reflect run-to-run variation.

The full-image loop called `DecodeWithLimits` with default limits.
The preview loop used `DecodePreviewBytes`. Run the [photo benchmarks](../testing.md#decoder-performance)
and [large image benchmarks](../testing.md#large-images-and-encoders)
for the corresponding workloads with Go's standard benchmark timer.
Full HD uses the tiled blackbuck image. The larger files come from
the local photo corpus. The HEIC and 512 × 512 AVIF inputs are
`internal/heif/testdata/alpha.heic` and `compressed512.avif`.
The small AVIF has SHA-256 `127ffdf368d0894e7aa2755e3def864d8f8691c101673882d3da8bcf3c9dd750`
in the [comparison corpus](2026-12-30-decoder-5fc49cc.tsv).

Full-resolution output hashes matched for every timed input and all
12 large files. Additional checks matched 129 comparison entries and
430 image files from the repository and Go test data. These sets overlap.

## Huffman table allocation

A separate run compared `d005985`, an experimental shared Huffman builder
and the retained format-specific implementations. It used the same host,
CPU and in-memory timing loop with default Go build tags. Six rounds
covered all six possible build orders. All decoded pixel hashes matched.

| Image | Baseline (ms) | Shared (ms) | Format-specific (ms) | Allocations, baseline → shared → format-specific |
|---|---:|---:|---:|---:|
| JPEG baseline, 1920 × 1080 | 5.725 | 5.704 | 5.465 | 16 → 16 → 16 |
| JPEG progressive, 3840 × 2160 | 91.317 | 91.910 | 89.857 | 19 → 19 → 19 |
| WebP lossless, 1920 × 1080 | 18.083 | 18.127 | 18.343 | 38 → 32 → 32 |
| WebP lossless, 3840 × 2160 | 143.353 | 140.076 | 139.426 | 602 → 400 → 400 |
| ETC1S `etc1s.basis`, 13 × 9 | 0.01271 | 0.01220 | 0.01200 | 52 → 44 → 44 |
| ETC1S `etc1s-rgba.ktx2`, 12 × 8 | 0.01184 | 0.01146 | 0.01132 | 102 → 94 → 94 |

The format-specific implementations kept all measured allocation savings.
[VP8L](../../internal/vp8l/huffman.go) stores lengths as bytes and assigns
codes directly, saving 429,888 allocated bytes per 4K decode.
[ETC1S](../../internal/basiscodec/etc_entropy.go) builds the temporary
length table on the stack. The two tiny ETC1S fixtures emphasize setup
costs. Treat small timing differences cautiously. Even the JPEG control
varied despite identical decoder source in the baseline and final builds.
