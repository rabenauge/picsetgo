# DDS, JPEG 2000 and WebP measurements, 2027-01-01

Small DDS previews saw the largest improvement. On a 4000 × 4000 DXT5
texture, decoding a 128 × 128 preview took 2.16 ms, down from 70.95 ms.
The decoder sampled blocks from the original texture. This file has no
smaller mipmaps.

The [JPEG 2000 follow-up](2027-01-01-jpeg2000.md) measures the subsequent
lossless decoder changes separately.

## Results

The baseline is PicSetGo v0.6.4 (`d5065ab`). Each column shows the median
of six runs. Times cover in-memory decoding. Bytes count total Go heap
allocations per call and exclude file reads. They do not measure peak RAM.

| Input and operation | Before ms | After ms | Time change | Before B/op | After B/op |
|---|---:|---:|---:|---:|---:|
| DDS DXT5 preview | 70.95 | 2.16 | −97.0% | 64,072,320 | 68,400 |
| JP2 preview | 102.69 | 98.91 | −3.7% | 35,407,792 | 35,388,224 |
| Raw J2K preview | 101.46 | 105.08 | +3.6% | 34,412,928 | 34,403,192 |
| Lossless WebP preview | 146.23 | 135.45 | −7.4% | 2,168,362 | 1,250,858 |
| Lossless WebP full decode | 155.07 | 138.79 | −10.5% | 34,051,426 | 34,051,426 |

The 3840 × 2160 photo yielded 128 × 72 previews. JPEG 2000 timings
overlap and move in opposite directions, so these runs show no consistent
speed improvement for that codec. Both JPEG 2000 variants now pass the
320 MiB preview check that failed on v0.6.4. The source raster still
has to fit. The component check uses the reduced resolution and runs
again before any full-resolution retry.

The WebP preview allocated 42.3% fewer bytes. The decoder uses smaller
batches, updates the color cache as pixels arrive and processes common
prediction modes in runs. WebP improved in five of six preview pairs and
four of six full-image pairs. Host load varied. The timings cover individual
files and exclude application work such as cache lookups and display.

## Reproduction and pixel checks

[Raw runs](2027-01-01-preview-performance.tsv) ·
[Fixture source and checksums](2026-12-30-large-images.md#source-files) ·
[Generating the corpus](../testing.md#large-images-and-encoders)

Linux amd64, Ryzen 7 7730U, Go 1.27.5, default build tags. Build a test
binary from each revision with the same Go toolchain. Run the two commands
below for each binary, alternating which binary runs first in each pair.
Each run averages three calls per file on logical CPU 3.

```sh
export PICSETGO_LARGE="$PWD/build/benchmarks/large"
go test -vet=off -c -o build/decoder-bench ./internal/decodercompare
taskset -c 3 build/decoder-bench -test.run '^$' -test.bench '^BenchmarkLargePreview$/(texture-dxt|webp|photo-4k.j)' -test.benchtime=3x -test.benchmem -test.cpu=1
taskset -c 3 build/decoder-bench -test.run '^$' -test.bench '^BenchmarkLarge$/webp' -test.benchtime=3x -test.benchmem -test.cpu=1
```

All twelve large inputs matched across builds in `TestLargePixels`,
including complete decoded planes. With the new `TestLargePreviewPixels`
harness on both builds, the four timed previews had identical dimensions
and SHA-256 hashes of all NRGBA bytes at default limits. On the updated
build all twelve previews also matched their default output with
`MaxDecodedBytes` set to 320 MiB.
