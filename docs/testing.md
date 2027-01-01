# Testing picsetgo

[PicSetGo](../README.md) · [Documentation](README.md)

## Metadata field coverage

The [CI workflow](../.github/workflows/tests.yml) runs `make metadata-check`
on pushes and pull requests. It compares field coverage, transfers and
round trips with the checked-in TSV reports. Investigate differences before
updating the references.

The [field audit](verification/2026-12-22-metadata-coverage.md) checks
where each normalized photo field is stored, edited and removed. It includes
an optional Exiv2 comparison for JPEG tag paths and independent inputs.

### Independent readers

Run `make metadata-interop` with ExifTool and Exiv2 on PATH. The metadata
CI job installs both tools. Ordinary `go test ./...` skips this check when
a tool is missing. The explicit target requires both. Exiv2 must support
PNG eXIf. Tested locally with ExifTool 13.25 and Exiv2 0.28.5.

The [interoperability test](../metadata/all/interop_test.go) uses the tools
to create duplicate GPS and camera and lens serial fields in EXIF and XMP.
PicSetGo reads and edits JPEG, PNG, TIFF and WebP files, then removes the
sensitive fields. Both tools check the original, edit and cleanup. The test
also checks the unrelated HostComputer and Nickname values and compares
the encoded JPEG scan, PNG IDAT, TIFF strip and WebP VP8L bytes.

Run `go test ./metadata/xmp -fuzz FuzzSidecarRewrite -fuzztime=30s` for
additional malformed sidecar inputs. The ordinary suite exercises seed
packets, malformed container indexes and repeated MPO edits with an
unknown APP15 marker. The CLI and Node suites check the results of
native changes and view edits against the Go APIs.

## Metadata round trips

The [round-trip audit](verification/2026-12-22-metadata-roundtrip.md)
checks metadata transfer across all 34 export keys and converts six photo
formats back to their original formats. Run the
[audit script](../scripts/metadata-roundtrip.go) from the module root and
compare the output with the recorded results.

```sh
go run ./scripts/metadata-roundtrip.go > /tmp/metadata-roundtrip.tsv
diff -u docs/verification/2026-12-22-metadata-roundtrip.tsv /tmp/metadata-roundtrip.tsv
```

## Benchmarks

Run the [Go benchmarks](../internal/benchmarks/benchmarks_test.go) from the
module root. The suite uses checked-in fixtures and generated images. It
needs no external image corpus or native preview libraries.

```sh
make benchmark
make benchmark-decode
make benchmark-encode
make benchmark-preview
make benchmark-metadata
```

| Target | Timed operation | Additional metric |
| --- | --- | --- |
| `benchmark-decode` | `Decode` for stills and `DecodeAnimation` for all animation frames | MB/s of encoded input |
| `benchmark-encode` | `EncodeBytes`, including the output buffer | `encoded-B/op` for the average output size |
| `benchmark-metadata` | Read fields, rewrite a title, remove personal data or parse XMP | MB/s of input or XMP packet |
| `benchmark-preview` | `DecodePreviewBytes` with a 128 × 128 bounding box | MB/s of encoded input |

[Metadata cases](../internal/benchmarks/metadata_test.go) cover JPEG, PNG,
TIFF, WebP, ILBM and a read-only NEF. Use
`make benchmark-metadata BENCH_FILTER='^jpeg.*/rewrite'` to focus on writes.
The benchmark prepares fields before timing and streams output to
`io.Discard`. Baselines made before these cases were added need refreshing.

Each case reports elapsed time (`ns/op`), allocated Go heap bytes (`B/op`)
and allocation count (`allocs/op`). Input throughput uses the entire file
size, even when a preview reads only part of it. Allocation totals do not
measure peak memory. File reads, decompression of test fixtures and input
preparation happen before timing starts.

JPEG, JP2, J2K, OpenEXR, PNG, TGA, GIF and all WebP photo settings share a 570 × 375 photo. The 1080p
cases use the same transparent image for JPEG compositing over white and
PNG export with alpha. Other cases cover opaque and transparent 16-bit PNG,
opaque 16-bit TIFF and four-frame GIF,
APNG and WebP animations. Loading and previews also cover Nikon NEF, AVIF,
DDS, ILBM and Koala. The regular Go tests check the sample dimensions,
formats, frame counts and preview bounds.

Use `make benchmark-preview` to measure decoding and scaling together.
The [scaling tests](../internal/previewscale/scale_test.go) compare preview
pixels with `draw.ApproxBiLinear`. The JPEG and 16-bit PNG tests compare
the encoded bytes with Go's standard encoders, including strided subimages.

Use `make benchmark-encode BENCH_FILTER='^webp-(lossless|animation)'`
to compare default, low-memory and fast lossless searches on the same
photo. The animation cases cover default and low-memory output. Compare `encoded-B/op` as well as time and allocations.

Run `make benchmark-encode BENCH_FILTER='(apng|webp-local|webp-animation|png-16bit)'`
to check animation and 16-bit PNG export. The `-local` cases move a
square across a fixed background. The GIF square is opaque. The `-animation` cases
change pixels across most of the canvas.

The Make targets set `GOMAXPROCS=1` with `-cpu=1` and a target time
of 300 ms per case. Use `BENCHTIME=1x` for a quick smoke test. To compare
revisions, run the same command on each revision with the same Go version
and an idle machine. Save the second run as `after.txt` and compare the
files with [benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat).

```sh
make benchmark BENCH_FILTER='^(jpeg|png)' BENCHTIME=1s BENCHCOUNT=10 > before.txt
benchstat before.txt after.txt
```

`BENCH_FILTER` is a regular expression matched against case names.
For generated inputs, encoder changes can also change the bytes measured
by the loading and preview benchmarks. Check output sizes alongside timings.

## Benchmark comparisons

```sh
make benchmark-baseline BENCH_FILTER=gif
# Change the encoder, keeping the same host, Go version and benchmark settings.
make benchmark-compare BENCH_FILTER=gif
make benchmark-report
```

Omit the filter on both measurements to cover the full suite. The first
two commands run each case three times by default. Change `BENCHCOUNT`
or `BENCHTIME` on both commands for longer samples. The files
`baseline.txt`, `current.txt` and `report.md` live in
`BENCH_DIR` (default `build/benchmarks`). Give separate comparisons
different directories. The report target reuses saved data without timing
anything. The tool rejects incomplete runs and mismatched OS, architecture
or CPU descriptions.

The table compares medians. An increase above a limit is a regression.

| Variable | Measured value | Default increase allowed |
| --- | --- | ---: |
| `BENCH_TIME_PCT` | Nanoseconds per operation | 15% |
| `BENCH_BYTES_PCT` | Allocated bytes | 5% |
| `BENCH_ALLOCS_PCT` | Allocation count | 5% |
| `BENCH_SIZE_PCT` | Encoded bytes | 5% |

`benchmark-compare` fails after writing the report if any case has
regressed or disappeared. New cases are listed separately. Use
`BENCH_CHECK=false` for an informational comparison or
`make benchmark-report BENCH_CHECK=true BENCH_TIME_PCT=20`
to recheck a saved run. Repeat noisy timing results on an idle host.
The [GitHub Actions workflow](../.github/workflows/benchmarks.yml)
runs on pull requests against the base commit and on pushes to main
against the previous commit. It also accepts a manual reference. The
[runner](../scripts/check-benchmarks.sh) builds both versions before timing
them, alternates the order over three pairs and checks the four thresholds
above. Missing cases also fail the check. The job summary contains the
comparison. Inspect small changes on a quiet machine before drawing conclusions.

To run the same check locally, use `make benchmark-check`. The reference
defaults to `HEAD`. Set `BENCH_REF` to an available commit with the benchmark
suite. Use a separate `BENCH_DIR` to keep prior baseline and current files.

```sh
make benchmark-check BENCH_REF=bb8edbe BENCH_FILTER='(png-photo|gif-photo)' BENCH_DIR=build/benchmarks/check
```

### GIF measurements for 0.6.4

Three 250 ms runs per encoder case on an AMD Ryzen 7 7730U with Go 1.27.5,
Linux amd64, one CPU. The same fixtures were run with the previous and
updated GIF encoders. Results describe this machine and these inputs.

| Case | Median ms | Allocated bytes | Allocations | GIF bytes |
| --- | ---: | ---: | ---: | ---: |
| Photo | 118.25 → 8.92 | 582,400 → 575,753 | 20 → 21 | 85,295 → 71,401 |
| Moving square | 8.34 → 3.42 | 1,779,511 → 467,240 | 327,717 → 32 | 1,489 → 628 |
| Full animation | 0.84 → 0.78 | 648,496 → 320,200 | 29 → 14 | 9,412 → 9,376 |

Run `go test ./internal/benchmarks -run TestGIFPhoto -v` to compare
file size and mean squared error over 8-bit RGB channels. The error
fell from 240.67 to 33.61 on this photo. See also the
[AVIF and JPEG XL checks](verification/2026-12-30-export-codecs.md).

## Large images and encoders

The [large image comparison](verification/2026-12-30-large-images.md)
uses local files. The [generator](../scripts/large-images.sh) needs Bash,
`sha256sum`, ImageMagick 7 with JPEG, JPEG 2000, WebP, PNG and DDS support,
and a trusted landscape photo of at least 6000 × 4000 pixels. It defaults
to `/usr/share/digikam/about/images/body-background.jpg`. Use a dedicated
directory for each source. A cached directory with a SHA256SUMS file is
verified and reused even if `BENCH_PHOTO` changes.

```sh
export BENCH_PHOTO=/path/to/landscape.jpg
make benchmark-images
make benchmark-large BENCHTIME=1x BENCHCOUNT=3
make benchmark-large BENCH_FILTER=progressive
PICSETGO_LARGE="$PWD/build/benchmarks/large" go test ./internal/decodercompare -run '^$' -bench '^BenchmarkLargePreview$/photo-4k' -benchmem -cpu=1 -count=3
PICSETGO_LARGE="$PWD/build/benchmarks/large" go test -count=1 -v ./internal/decodercompare -run '^TestLargePixels$'
PICSETGO_LARGE="$PWD/build/benchmarks/large" go test -count=1 -v ./internal/decodercompare -run '^TestLargePreviewPixels$'
make benchmark-encoders ENCODER_RUNS=3
```

Set `LARGE_DIR` to change the cache location. Save the verbose test output
from each build to compare input hashes and full decoded plane hashes.
The [preview benchmark](verification/2026-12-30-decoder-optimizations.md#jpeg-2000-previews)
fits each image into a 128 × 128 box. Omit `/photo-4k` to include all formats.
The [DDS, JPEG 2000 and WebP comparison](verification/2027-01-01-preview-performance.md)
uses the same box. `TestLargePreviewPixels` reports the dimensions and
pixel hashes and checks that a 320 MiB decode budget yields the same pixels.
The [JPEG 2000 follow-up](verification/2027-01-01-jpeg2000.md) compares full
decoding and previews with one and four CPUs. For a grayscale benchmark
without the photo corpus, run
`go test ./internal/jpeg2000 -run '^$' -bench BenchmarkLosslessJPEG2000 -benchmem`.
The generated files stay local. Normal Go tests require no large photo.

For a JPEG 2000-heavy workload, try Go profile-guided optimization (PGO).
Run `make build-jpeg2000` to collect the profile and build a separate
full CLI at `build/benchmarks/picsetgo-jp2`. See the [paired measurements](verification/2026-12-30-performance.md#jpeg-2000).
The optional profile target records a single full JP2 decode, including
the entropy and inverse wavelet code in the codec dependency. Compare the
result on raw J2K and your own workload before selecting a build.

```sh
make profile-jpeg2000
profile="$PWD/build/benchmarks/jpeg2000.pprof"
go tool pprof -top build/benchmarks/profile-decoder "$profile"
make benchmark-large BENCH_FILTER=j2k BENCHCOUNT=3 BENCHTIME=1x
GOFLAGS="-pgo=$profile" make benchmark-large BENCH_FILTER=j2k BENCHCOUNT=3 BENCHTIME=1x
go build -pgo="$profile" -o build/benchmarks/picsetgo-jp2 ./cmd/picsetgo
```

The profile is local and specific to the workload. Ordinary builds are
unchanged. Regenerate it when the workload or the codec changes.

The encoder comparison also requires a C++17 compiler, `pkg-config`,
Qt 6 Gui, libvips and ImageMagick 7 MagickWand development files and
JPEG, PNG and WebP writers. It writes `build/benchmarks/encoder-comparison.md`.
Choose an odd `ENCODER_RUNS` from 1 to 999. For a single CPU on Linux,
prefix the make command with `taskset -c 3` or another available CPU.
The [driver](../internal/encodercompare/main.go) measures encoding into
memory, checks the dimensions and reports RGB PSNR and counts of changed
alpha and hidden RGB pixels. See the report for the exact inputs and modes.

## Decoder memory

Run `make benchmark-memory` for Go heap measurements without the C++ workers.
It reuses the [decoder corpus](#decoder-performance). Go, Bash and Python 3
are required. To include HEIC on Linux with libheif development files, run

```sh
make benchmark-memory DECODER_TAGS=libheif DECODER_CPU=3 DECODER_RUNS=3
```

The driver warms up once per file and measures the differences in
`runtime.MemStats.TotalAlloc` and `Mallocs` around each full decode.
It runs with one Go processor. Use an odd number of calls (default 7).
`build/decoder-compare/memory.tsv` contains per-file medians, hashes and
dimensions. `memory.md` summarizes the corpus by format and lists the
fixed-size photo cases separately. See the [recorded run](verification/2026-12-30-decoder-memory.md).
Counters include process-wide Go runtime activity. They exclude native heap
allocations and input reading. To measure peak resident memory on Linux with `/proc` mounted, use
`make benchmark-peak DECODER_TAGS=libheif DECODER_RUNS=3`. It also records
the allocation medians and writes `peak.tsv` and `peak.md` beside the
allocation reports. Each input gets one fresh child process for a cold
full decode. `peak_rss_kib` is the kernel's `VmHWM` in KiB, including the
input, runtime, native libraries and output. It includes process startup
and is subject to page accounting granularity. Compare the [recorded run](verification/2026-12-30-decoder-peak.md) on the same host.

## Decoder performance

The [updated decoder comparison](verification/2026-12-30-decoder-current.md)
covers 88 PicSetGo decoders including HEIC. It separates the test corpus
from fixed-size photos. The [per-file TSV](verification/2026-12-30-decoder-current.tsv)
includes SHA-256, encoded size, dimensions, frames, timings in nanoseconds,
loader identifiers and validation results.

The optional comparison requires Bash, Go, Python 3, a C++17 compiler,
`pkg-config` and development packages for Qt 6 Gui, libvips and
ImageMagick 7 MagickWand. Install the Qt and libvips format plugins
you want to measure. Ordinary Go benchmarks do not need these packages.
From the repository root run

```sh
make benchmark-decoders
# Include HEIC with libheif development files and pin the run on Linux.
make benchmark-decoders DECODER_TAGS=libheif DECODER_CPU=3
```

[The runner](../scripts/compare-decoders.sh) collects successful inputs up
to 8 MiB from the Go suite with a temporary [overlay](../scripts/decoder-corpus.py).
Use trusted fixtures only. The runner reuses the input directory for the
same tags. Set `DECODER_DIR` to a new directory to collect a fresh corpus
or point `DECODER_CORPUS` at a flat directory of known PicSetGo inputs
up to 64 MiB each. Without the `libheif` tag, expect a missing HEIC
fixture in the log.
Test-generated bytes may vary between collections. Reuse the same directory
to compare revisions and check the recorded hashes.

By default, `build/decoder-compare/` holds individual `pass-*.tsv` files,
logs with versions and plugin diagnostics, `comparison.md` and
`comparison.tsv`. Each pass takes the median of `DECODER_RUNS` timed
decodes per input after one warm-up. The [report](../scripts/decoder_report.py)
takes the median across `DECODER_PASSES` independent runs. Both counts
must be positive and odd, defaulting to seven decodes and three passes.
Regenerate the report or run the calculation tests with

```sh
dir=build/decoder-compare
python3 scripts/decoder_report.py "$dir/comparison" "$dir/pass-1.tsv" "$dir/pass-2.tsv" "$dir/pass-3.tsv"
python3 -B scripts/test_decoder_report.py
```

To compare two or three saved runs, give the [history report](../scripts/decoder_history.py)
their combined TSVs in chronological order. It matches by suite, decoder,
input hash, byte count, dimensions and frame count. It rejects missing or
duplicate inputs and changed peer status, loader or sampled error. Check
the raw TSVs separately if a compatibility change prevents comparison.

```sh
v=docs/verification/2026-12-30-decoder
python3 -B scripts/decoder_history.py "$v-comparison.tsv" "$v-5fc49cc.tsv" "$v-current.tsv"
```

For the separate [large-file run](verification/2026-12-30-decoder-history.md#large-files),
prepare the [photo corpus](#large-images-and-encoders) and build the workers
as above. In Bash, use an empty input directory and omit the smaller photos.
Adjust CPU 3 to an available logical processor.

```sh
make benchmark-images
dir=build/decoder-compare
large=$(mktemp -d "$dir/large.XXXXXXXX")
mkdir "$large/inputs"
cp build/benchmarks/large/{jpeg-*,photo-*,progressive-*,rgb-*,texture-*,webp-*} "$large/inputs/"
export GOMAXPROCS=1 OMP_NUM_THREADS=1 OPENBLAS_NUM_THREADS=1 MAGICK_THREAD_LIMIT=1 VIPS_CONCURRENCY=1
for n in 1 2 3; do
    taskset -c 3 "$dir/driver" -worker "$dir/worker" -photos=false -runs 3 "$large/inputs" \
        > "$large/pass-$n.tsv" 2> "$large/pass-$n.log" || exit 1
done
python3 -B scripts/decoder_report.py "$large/comparison" "$large"/pass-{1,2,3}.tsv
```

This smaller set deliberately covers only a few decoders. Use the SHA-256
values in `SHA256SUMS` to identify individual files in the combined TSV.

Use the Go-only photo benchmark for time and allocations on the same
512 × 512 and 1920 × 1080 inputs as the comparison. The central suite
uses a separate 570 × 375 photo. Run these commands in Bash.

```sh
go test ./internal/decodercompare -run '^$' -bench '^BenchmarkPhoto$/(jp2|j2k|jpeg|webp|tiff|tga|png)$' -benchmem -cpu=1 -count=5
make benchmark-decode BENCH_FILTER='^(jpeg-q85|jp2-photo|j2k-photo|png-photo|webp-lossless|tga-photo)$' BENCHCOUNT=5
go test ./internal/{jpeg420,vp8l,basiscodec,pngimage} ./formats/{jpeg,jpeg2000,webp,basis,ktx2,tiff,tga,xpm}
```

The [JPEG Huffman tests](../internal/jpeg420/huffman_test.go) cover
incomplete tables and the reserved all-ones code. [Lossless WebP](../internal/vp8l/huffman_test.go)
and [Basis Universal ETC1S](../internal/basiscodec/etc1s_test.go) check
invalid lengths and require complete trees for multiple symbols. For a
single symbol, VP8L consumes zero bits and ETC1S reads the declared length.

The [JPEG tests](../internal/jpeg420/decode_test.go) compare Y, Cb and Cr
planes with Go's decoder, including partial edge blocks. The
[PNG tests](../internal/pngimage/rgb_test.go) compare all five filters
and exercise split chunks, transparency, checksums and invalid scanline
lengths. The [VP8L tests](../internal/vp8l/decode_test.go) compare lossless
pixels with `golang.org/x/image/vp8l`. The [JPEG 2000 checks](../internal/jpeg2000/metadata_test.go)
compare partial and full header reads.

### Measurement and validation

The [Go driver](../internal/decodercompare/main.go) calls `DecodeWithLimits`
with default limits. Separate persistent [workers](../scripts/decoder-compare.cpp)
call `MagickReadImageBlob`, `vips_image_new_from_buffer` followed by
`vips_image_copy_memory` to force evaluation, and Qt's `QImageReader::read`
on a `QBuffer`. All receive the same bytes without filename hints.
The runner requests one thread per engine and disables the libvips operation
cache. Timers exclude fixture generation, reading the input, process startup,
pipe traffic, output validation and explicit destruction of the result.
Go garbage collection can occur during a decode.

Each peer must return the same dimensions and pass a warm-up check on a
16 × 16 grid of premultiplied RGBA8 samples. The mean absolute channel
difference must be at most 4, every channel difference at most 64 and
alpha differences at most 8 on a 0–255 scale. The TSV records the largest
per-pass mean error in `*_mae`. Only `ok` timings enter comparisons.

| Status | Meaning |
|---|---|
| `multi` | PicSetGo returned multiple frames, ImageMagick returned several images or libvips returned stacked pages. Qt and libvips normally read the primary image. |
| `decode`, `repeat` | The initial or a subsequent read failed. |
| `dimensions`, `pixels` | The peer's size or sampled output differed beyond tolerance. |
| `sample` | The worker could not extract comparable colors. |
| `worker-error` | The worker stopped responding or the 30-second per-input deadline expired. |
| `unstable` | The status or loader changed between passes. |

The [performance audit](verification/2026-12-22-decoder-performance.md) compares
full and preview decode times, allocated Go bytes and allocation counts for
the 66 decoders registered at the time, including optional HEIC.

## Bounded previews

The [decoder memory audit](verification/2026-12-21-decoder-limits.md) compares
the same input corpus before and after the fixes. Its [updated matrix](verification/2026-12-21-decoder-limits-fixed.tsv)
covers the 66 formats registered at the time. The regression tests check exact and
undersized budgets for native samples, padded rows, document layers,
icon states, distinct frames and still previews.

Run these commands from the module root. The libheif suite needs the native SDK and an HEVC decoder. Use Bash for brace expansion. The adapter tests use libjpeg and
libpng 1.6 development headers. The pure Go checks require neither library.

```sh
go test -vet=off -count=1 -tags libheif ./...
go test -vet=off -race -count=1 -tags libheif . ./internal/{imagelimit,heif,winicon,previewcodec/jpegcodec} ./formats/{icns,amigaicon,ico,cur,ani,openraster,cameraraw,jpeg,webp,iff,dds,pvr,openexr,jpegxr,gif,degas,avif} ./adapters/nativepreview/...
go test -vet=off -race . ./adapters/nativepreview/... ./formats/jpeg ./formats/jpeg2000 ./formats/cameraraw ./formats/psd ./formats/openraster ./formats/krita
CGO_ENABLED=0 go test -vet=off . ./formats/all ./formats/jpeg2000 ./adapters/nativepreview/...
```

JPEG tests verify all eight EXIF orientations in both byte orders, unchanged
stored pixels, invalid tags and cancellation during rotation. The native
adapter test fits a three-scan JPEG into a portrait box with a 48-pixel
budget and checks that red appears above blue.

The fixtures exercise detection without pixel data, caller limits, cancellation,
stored PSD and camera previews, EPSI, companion errors, alpha-aware PNG
reduction, progressive and separate-scan JPEGs and full-range sYCC conversion.
The concurrency test encodes a patterned HTJ2K image and verifies every sample
of each parallel decode. Run `go test -vet=off . ./formats/pvr` to check
Dreamcast PVP discovery, 4-bit and 8-bit indices with and without mipmaps,
truncation, invalid palette data and preview limits.

## Browser converter

Rebuild the static bundle after changing a codec or the browser bridge.
The JS/WASM tests run the bridge with Node.js. The Linux browser integration
test starts headless Chromium on a temporary profile and serves fixtures over
loopback. Set `PICSETGO_BROWSER` to select another Chrome executable. It checks both streaming and buffered WASM loading, recovery from a
bad input, binary downloads, source metadata and automatic animation export.
The Node tests cover all eight metadata policies, legacy calls, missing
adapters, precise DPI and frame-local fields. Chromium checks custom and
privacy selections, strict failures, warnings before download, the comparison
table and byte-for-byte ICC extraction after reopening an exported PNG.
An ILBM fixture exercises palette navigation, CRNG, CCRT and DRNG playback,
reset, narrow layouts and cleanup when switching files.

```sh
./docs/wasm-example/build.sh
GOOS=js GOARCH=wasm go test -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./formats/eps ./cmd/picsetgo-wasm
go test -tags=browser -count=1 ./cmd/picsetgo-wasm
```

## Retro screen metadata

Run `go test -count=1 ./metadata/retro` to check Atari, Commodore and ZX Spectrum metadata.
Run `go test -count=1 ./formats/all -run MacPaint` to check MacPaint detection,
PackBits validation, MacBinary data forks and the read-only metadata adapter.
The Atari reference test compares the active palette and dimensions
against the pixel decoder for 56 DEGAS and NEOchrome files.

## IFF retro metadata

The [comparison tests](../formats/iff/metadata_compare_test.go) run the
decoder and metadata reader on the same IFF files. The reference run covered
13 files in `testimgs/iff` and 746 in `testimgs/amiga/assets`. Checks include
geometry, display modes, masking, hotspots, stored palette entries for
indexed images, cycle declarations and cumulative ANIM frame timing.
Six generated cases check decoded pixels against CRNG, CCRT and DRNG cycles
and PCHG, SHAM and CTBL scanline changes.

Separate [decoder tests](../formats/iff/direct_test.go) cover RGB8, RGBN
and DEEP. The [adapter tests](../metadata/iff/adapter_test.go) check
channel depths, comments, pixel aspect changes and byte preservation
of the encoded raster and its padding.

```sh
go test -count=1 -run '^TestRetroMetadata' ./formats/iff
go test -count=1 -run 'DirectIFF|RGB8ADPro|Deep' ./formats/iff ./metadata/iff
```

## Camera RAW Preview Import

The reference run covered **20 original files from 18 RAW families**. The largest preview and smallest thumbnail matched the expected dimensions and full stored-orientation RGBA8 hashes in all 40 comparisons. Independent Pillow quadrant means matched within two channel levels. ExifTool 13.36 supplied the preview payloads or strip descriptions. The optional corpus retains the original files outside the repository. A compact Nikon D2H fixture with its sensor strip zero-filled also runs in offline CI. The [fixture guide](../testimgs/cameraraw/README.md) gives the per-file licenses, reference generation, download command and reproduction steps.

| Operation | Median time | Input bytes read | Allocated bytes | Allocations |
| --- | ---: | ---: | ---: | ---: |
| Nikon D2H metadata | 22.6 µs | 5,982 | 33,536 | 164 |
| Nikon D2H thumbnail, 160 × 120 | 99.8 µs | 63,582 | 182,220 | 185 |
| Nikon D2H largest preview, 570 × 375 | 3.68 ms | 114,606 | 481,793 | 177 |
| Damaged 640 × 480 JPEG falling back to 160 × 120 | 0.94 ms | 7,318 | 557,471 | 67 |

These are medians of three 300 ms runs on Linux/amd64, Go 1.27.4, one Go processor, AMD Ryzen 7 7730U. Each iteration starts with a fresh seekable reader over memory. Bytes read include repeated header reads. The NEF is 3,236,017 bytes and the fallback case uses generated JPEGs. A separate seek-only test fails immediately on access to its sensor range.

```sh
go test ./formats/cameraraw -run '^$' -bench 'Camera' -benchmem -benchtime=300ms -count=3 -cpu=1
go test -race ./formats/cameraraw ./formats/all
go test ./formats/cameraraw -run '^$' -fuzz '^FuzzCameraContainers$' -fuzztime=15s
```

**Architecture and changed files.** The new parser, metadata extraction, thumbnail selection and tests are in `formats/cameraraw/`. The TIFF directories, CR3 boxes and RAF sections feed the same candidate selector. `decoder.go` and `reader.go` allow a registered format to specialize another format's signature when both opt in. The TIFF decoder opts in and also works on its own. `internal/imagelimit` handles seek-only sources. Shared JPEG/TIFF sizing, Photoshop resource headers and ISO box lengths live in `internal/previewcodec`, `internal/photoshopresource` and `internal/bmff`. Existing JPEG, TIFF, PSD and JP2 code uses these helpers. The result uses the existing image, metadata, warning and error types. The bundled import list, native CLI, static WASM binaries, README, changelog and fixture inventory include the new format.

**Integration and limits.** The native suite, targeted race tests, fuzz smoke tests, `go vet` and the Node-hosted WASM tests passed. The CLI identified all 17 automatic families. CR2, CR3, NEF, RAF and MEF produced byte-identical PNGs via CLI and the distributed WASM bridge. The Wails service and CLI also produced the same Nikon PNG. RAW-only, TIFF-only and combined builds reported their expected decoders. CGO-disabled amd64 CLI builds were checked for Linux, FreeBSD, Windows and macOS. Execution was checked on Linux and under WebAssembly.

For supported preview layouts and the explicit 3FR API, see the [import documentation](formats/camera-raw.md#reading-embedded-previews). Additional cameras, undocumented MakerNote variants, BigTIFF DNG, unsupported preview codecs and CR3 HDR/burst tracks remain outside the verified matrix. Historical CRW, MRW, X3F, Kodak RAW and Leaf MOS were deferred. RAW sensor development, camera color transforms and display rotation are outside the importer's scope.

## Photoshop PSD and PSB

The normal Go suite uses in-memory fixtures, independent ZIP prediction vectors
and two small [ImageMagick reference documents](../testimgs/psd/README.md).
It compares all 16 bits of their RGB pixels. No external program or network
connection is needed. The browser bridge test converts the PSB to PNG and
examines a 16-bit pixel through the JavaScript entry point.

```sh
go test ./...
go test -race ./...
CGO_ENABLED=0 go test ./...
make wasm
make build FORMATS=psd
go test ./formats/psd -run '^$' -bench . -benchmem -cpu=1
go test ./formats/psd -run '^$' -fuzz '^FuzzDocument$' -fuzztime=30s
go test ./formats/psd -run '^$' -fuzz '^FuzzThumbnailResources$' -fuzztime=30s
go test ./formats/psd -run '^$' -fuzz '^FuzzCompositeCompression$' -fuzztime=30s
```

**Reference checks.** Development verification used the 216 PSD/PSB documents
in the psd-tools 1.10.13 corpus. The decoder read 197 composites. Eighteen
files explicitly declared that their composite was unavailable. One used
Multichannel mode. The corpus stays upstream. [psd-tools reference files](https://github.com/psd-tools/psd-tools/tree/v1.10.13/tests/psd_files)

- All RGBA bytes matched Pillow 11.1.0 on `0layers.psd`, `1layer.psd` and
  the 4 × 4 RGB8, grayscale8 and indexed examples. The bitmap swatch matched
  ImageMagick, including black/white polarity.
- All 206 embedded JPEG thumbnails decoded at the reference dimensions. At
  three sampled coordinates per thumbnail, 1,620 of 1,854 channels matched
  Pillow/libjpeg exactly. The largest difference was 2/255 using integer DCT
  and matching chroma upsampling. Legacy BGR and raw thumbnails have separate
  generated pixel tests.
- Prediction vectors were independently constructed and decoded with psd-tools
  at 8, 16 and 32 bits. The 32-bit tests check exact bit patterns before tone
  mapping. Lab reference swatches include checks against LittleCMS and the
  paired Photoshop 16-bit Lab and RGB examples, with tolerances specified in
  the pixel tests. Device CMYK and duotone previews are approximations.
- OpenEXR round-trips the tested native float samples exactly. The RGBE/XYZE
  reference test uses absolute tolerance 0.05 for the positive (4, 2, 1)
  swatch, allowing for shared-exponent quantization. SDR previews use the
  same luminance-based Reinhard and sRGB conversion as other PicSetGo codecs.

**Upstream comparison.** The original go-images/psd v0.1.0 provided the
planar layout, PackBits decoding and parts of the color conversion. It skipped
document resources, treated extra RGB channels as alpha, and did not decode
ZIP or floating-point composites. PicSetGo adapts the relevant code internally,
so its extended decoder owns the single standard-image registration. The
original [BSD-3-Clause notice](licenses/go-images-psd-LICENSE) accompanies the
distribution. There is no native image library or external runtime tool.

The following are median results from three 300 ms runs of the public
seekable-reader decoders with one Go processor on Linux/amd64, Go 1.27.4,
AMD Ryzen 7 7730U. Input bytes were already in memory. Each pair is
PicSetGo / go-images v0.1.0. Small files illustrate the cost of collecting
resource and layer metadata. Allocated bytes are cumulative per operation.

| Document | Time | Allocated bytes | Allocations | Input bytes read |
| --- | ---: | ---: | ---: | ---: |
| 0layers.psd, 1600 × 1200 | 8.32 / 15.96 ms | 13,484,160 / 13,598,346 | 48 / 3,618 | 114,062 / 114,064 |
| 4 × 4 RGB PSD | 10.87 / 1.91 µs | 24,424 / 22,169 | 184 / 15 | 18,793 / 23,308 |
| 5 × 5 16-bit PSB | 12.39 / 2.03 µs | 24,872 / 22,457 | 199 / 15 | 19,000 / 23,482 |
| 1024 × 1024 RGB, raw | 3.26 / 6.80 ms | 7,341,524 / 7,343,159 | 27 / 16 | 3,145,768 / 3,145,768 |
| 1024 × 1024 RGB, RLE | 3.80 / 8.78 ms | 7,351,862 / 7,395,976 | 30 / 3,089 | 55,336 / 55,336 |

Peak RSS across the comparison matrix, including the Go runtime and test
harness, was 35,288 KiB for PicSetGo and 34,636 KiB for upstream. These
figures describe this run. The Go benchmarks additionally report input bytes
read, allocations and time for ZIP, ZIP prediction, native float, configuration
and JPEG/raw thumbnail extraction.

A separate 300 ms run with the same CPU and Go version gave the following
end-to-end figures for the additional APIs. The 160 × 128 embedded previews
follow a 1 MiB XMP resource in a seekable document. The configuration fixture
contains a 1024 × 1024 RGB composite.

| Operation | Time | Allocated bytes | Allocations | Input bytes read |
| --- | ---: | ---: | ---: | ---: |
| 256² 8-bit RGB ZIP | 0.277 ms | 505,025 | 39 | 416 |
| 256² 16-bit RGB ZIP prediction | 0.857 ms | 963,777 | 39 | 805 |
| 256² float RGB PSB ZIP prediction | 1.162 ms | 833,805 | 40 | 1,586 |
| Embedded JPEG thumbnail | 0.160 ms | 63,368 | 33 | 1,724 |
| Embedded raw thumbnail | 0.060 ms | 83,272 | 25 | 61,524 |
| DecodeConfig | 0.001 ms | 1,248 | 21 | 46 |

## Retro conversion allocations

To measure decode time and allocated bytes for SIXEL repeats, 24-bit ILBM,
uncompressed DEGAS and Koala, run the same benchmark before and after a change.
It loads the input before timing each decoder.

```sh
go test ./formats/all -run '^$' -bench '^BenchmarkRetroDecode$' -benchmem -benchtime=300ms -cpu=1 -count=7
```

Run the writer and decode benchmarks with one and four parallel workers:

```sh
go test ./formats/all ./formats/atarist ./formats/degas -run '^$' \
    -bench 'Benchmark(NativeC64Export|NativeEncoding|CompressedDecode)$' -benchmem -benchtime=100x -cpu=1,4
```

The writer cases use an existing native raster and `io.Discard`, so they isolate
encoder work from input decoding and storage of the result. On Go 1.27.1
(linux/amd64), the three C64 writers went from about 64,000 allocations per
write to zero with warm buffers. The four Atari ST writers went from 3–5 to
zero under the same conditions. Pool startup and replenishment after garbage
collection can still allocate. Full compressed DEGAS decoding saves a 32,768-byte
heap allocation per image and returns independently owned pixels.

## Run the suite

From the repository root:

```sh
go test ./...
go test -race ./...
go test -coverpkg=./... -coverprofile=/tmp/picsetgo-coverage.out ./...
go tool cover -func=/tmp/picsetgo-coverage.out
```

`-coverpkg=./...` includes shared implementations reached through another
package, such as `internal/dib` through BMP/ICO and the public API through the
CLI and adapters. Package-local coverage alone can miss those executions.
Coverage measures executed statements; pixel assertions and malformed-input
cases are still needed to establish correctness.

If the default Go build cache is read-only, prefix the commands with
`GOCACHE=/tmp/picsetgo-go-cache`.

The [test image index](../testimgs/README.md) lists format sample directories,
reference corpora, source notes and regeneration instructions.

## Native handoff APIs

Run all imported native APIs and their registry integration together:

```sh
go test -count=1 ./formats/c64raw ./formats/c64bitmap ./formats/amigaplanar ./formats/amigaraw ./formats/iff ./formats/atarist ./formats/atari8 ./formats/zxspectrum ./formats/netpbm ./formats/all .
GOOS=js GOARCH=wasm CGO_ENABLED=0 go build ./formats/...
```

| Area | Reference coverage | Location |
| --- | --- | --- |
| C64 memory | 168 bitmap/character decode cases, explicit components, pixels, indices and errors | `testimgs/c64raw` |
| C64 conversion | 48 conversions, eight rejection cases and 72 native exports checked through existing Doodle/Art Studio/Koala decoders | `testimgs/c64bitmap` |
| Amiga | Seven profiles, 341 exchange, 357 raw and 438 conversion cases plus preserved input/chunk references | `testimgs/amiga` |
| Atari 8-bit | 113 decode, 51 encode, 48 analysis, 81 conversion, ten probe and eight automatic decode cases | `testimgs/atari8` |
| ZX Spectrum | Original SCR decode/probe/encode/analysis/conversion cases, FLASH preservation and native component ownership | `testimgs/zxspectrum` |
| NetPBM/PFM | 14 hand-authored files covering P1–P7/all PAM tuples/PF/Pf, exact native samples and encoder roundtrips | `testimgs/netpbm` |

Handoff binary buffers and RGBA arrays were extracted into actual native files,
component files and lossless PNGs. Manifests contain metadata and `$binary` /
`$rgbaPNG` file references; `internal/testfixture` reconstructs the original
values through small package-local wrappers. Original evidence remains available
when a demonstrated bug needs a corrected expectation. The per-directory READMEs
describe those exceptions.
No compressed JSON image bundle is needed to run the suite.

Additional regression tests cover invalid palettes before allocation, invalid
source palette indices, nil colors, inconsistent sampled-image layouts, owned
metadata, short/typed-nil writers and context cancellation. Amiga tests assert
literal PAL/NTSC monitor and SuperHires mode bits, including interlace and EHB.
Existing decoder/CLI tests remain separate from these explicit context APIs.

## HEIC and AVIF

The default suite tests AVIF decoding through gav1d, including alpha, rotation,
PNG export, metadata, malformed input, size limits, concurrent decoding and CLI
conversion. Encoder tests cover API/CLI discovery, defaults and option errors,
grayscale and alpha roundtrips, source ownership, animation rejection, image
limits and writer failures (including short writes).
It also tests brand detection, signature priority and HEIC setup
errors. No native library is needed for AVIF. To exercise native HEIC decoding,
install libheif and its HEVC decoder plugin as described in the README, then run:

```sh
CGO_ENABLED=1 go test -tags libheif ./...
CGO_ENABLED=1 go test -race -tags libheif ./...
CGO_ENABLED=0 go test -tags libheif ./...
go test ./internal/heif -run '^$' -fuzz '^FuzzDetect$' -fuzztime=10s -parallel=2
```

`internal/heif/testdata` contains small lossless fixtures with literal expected
RGB values. Native tests cover opaque/straight/premultiplied alpha, padded
native rows, primary-image rotation, every output PNG pixel, input immutability,
truncated containers, coded image limits before decoding and concurrent native
lifecycle operations. CLI tests convert both formats to PNG and inspect their
metadata. Encoder programs are needed only to regenerate fixtures, not to run
the tests. Keep native libheif and codec plugins updated independently of Go.

## JPEG 2000

`TestOpenJPEGFiles` checks every pixel of the Part 1 JP2 and J2K fixtures in
both serial and parallel decodes. `TestParallelHTJ2K` covers the process-wide
lock for HTJ2K and uncertain coding layouts. Keep that guard until a verified
release of the dependency fixes its shared state. For independent Part 1
files, measure throughput with

```sh
go test ./internal/decodercompare -run '^$' -bench '^BenchmarkConcurrentJPEG2000$' -benchmem -cpu=1,4 -benchtime=12x
```

On 2026-11-19 the HTJ2K regression passed five times under `-race` on PR commit
`5c6329f47cef`. PicSetGo's `jpeg2000`, `openexr` and `stdimage` package tests
also passed under `-race` with a temporary module replacement for that commit.

- [ ] Adopt a tagged `go-jpeg2000` release containing the fix for concurrent
  HTJ2K decoding. On 2026-11-19 PicSetGo pins `v1.5.12` and
  [upstream PR #6](https://github.com/mrjoshuak/go-jpeg2000/pull/6) is open.
  Before closing this item, verify the tagged release contains the fix, run
  its HTJ2K concurrency regression and PicSetGo's JPEG 2000 tests with the
  Go race detector, and rebuild the browser bundle. Update the README's
  concurrency note when the fixed version ships.

## OpenEXR

`formats/openexr` tests independent OpenEXR reference files for compression,
native HALF/FLOAT samples, raw-storage fallbacks and selected reference pixels.
Literal files cover PXR24, negative data windows, HDR/alpha previews, luminance,
layer selection, tiled edges and mip/ripmap levels. Malformed headers, offsets,
chunk coordinates, allocation limits and reader failures must return errors.
CLI and `formats/stdimage` tests cover discovery, PNG conversion and metadata.
See [fixture sources](../testimgs/openexr/README.md).

```sh
CGO_ENABLED=0 go test ./...
go test ./formats/openexr -run '^$' -fuzz '^FuzzDecode$' -fuzztime=15s -parallel=2
GOOS=js GOARCH=wasm CGO_ENABLED=0 go test -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./formats/openexr ./formats/stdimage
```

The WebAssembly execution test requires Node.js and exercises real decoding,
including the reference fixtures; the decoder needs no filesystem API.

## What the project-wide tests check

`anim_gif_test.go` loads two original ANIM-5 fixtures and converts them through
the public API to GIF. It checks every displayed pixel across two playback
loops, all three frame delays, palette changes, transparency and source-file
ownership. `cmd/picsetgo/anim_test.go` exercises both `.gif` output inference
and explicit `-format gif`. Export tests also check the 256-color exact palette
boundary and transparency when more colors require quantization. Fixture
provenance and reproducible generation are in `testimgs/iff/ANIM-fixtures.md`.

Most CLI tests call `run` directly with explicit arguments and output buffers.
Each call owns a fresh flag set; repeated and concurrent calls check that options
do not leak. A small subprocess suite still calls the real `main` and verifies
exit codes and stdout/stderr routing for help, inspection, conversion and errors.

| Area | Behavior checked | Tests |
| --- | --- | --- |
| Go image compatibility | Direct encoder use, nonzero bounds, exact 16-bit alpha, palette identity, empty wrappers, reader errors and preservation of custom decoder results | `image_test.go`, `reader_test.go` |
| Standard integration | Opt-in signatures, configuration without pixel allocation, agreement with decoded dimensions/color models, BMP CORE/palettes/bitfields, DDS/DXT1/pitch, TIM/TIM2 indexed/aligned layouts, IFF modes/late metadata, NetPBM variants and retained Go codecs | `formats/stdimage/*_test.go`, `formats/all/stdimage_isolation_test.go` |
| Explicit format readers | Error propagation for every format and legacy pixels, metadata, frames and warnings on original fixtures | `formats/all/reader_test.go` |
| Registry | Signature precedence over heuristics, NetPBM/TGA collisions, registration-order ties, first matching decoder, recognized-error propagation, metadata fallback, independent name snapshots, concurrent registration and decoding | `registry_test.go`, `formats/all/all_test.go`, `formats/all/netpbm_signature_test.go` |
| File pipeline | Detection by contents despite a misleading extension, file errors, PNG data URLs, preservation of source files | `pipeline_test.go` |
| Existing sample files | Koala, DEGAS, NEOchrome, tolerant GIF, truecolor ILBM, VDAT and all eight TIM files through the public registry; every output PNG pixel is compared with the decoded image | `pipeline_test.go` |
| DEGAS | Medium/high resolutions, compressed and screen-memory layouts, Elite trailers, monochrome polarity, word/row/screen edges, PackBits packet limits/no-ops and malformed files | `formats/degas/variants_test.go` |
| Atari ST/STE native APIs | 89 export, 120 decoder, 37 detection and 230 conversion handoff cases; reference bytes/pixels, ownership, cancellation, output limits, NEOchrome animation bounds, monochrome polarity and hardware-profile roundtrips | `formats/atarist/*_test.go`, `testimgs/atarist/README.md` |
| Palette conversion helpers | Deterministic color ordering, cancellation and rejection of invalid source palette references | `internal/rasterconvert/*_test.go` |
| Atari 8-bit | Fixed ROM glyphs at cell/screen edges, all 128 normal/inverse character pairs, 960/1024-byte layouts, padding isolation from pixels/metadata, exact PNG colors and invalid lengths | `formats/atari8scr/variants_test.go` |
| Art Studio | All raw/PRG layouts with/without border, load-address metadata, border-bit masking, fixed foreground/background colors, cell/screen edges, PNG pixels, input immutability and invalid lengths | `formats/artstudio/variants_test.go` |
| ZX Spectrum | Literal interleaved screen addresses, all ink/paper colors, bright attributes, cell boundaries, last-cell flash phases/delays through GIF, PNG pixels, input immutability and invalid file lengths | `formats/zxspectrum/variants_test.go` |
| Koala | Raw/address-prefixed payloads, little-endian load metadata, all four double-width pixel codes, cell/row/screen edges, unused color bits, fixed PNG colors and invalid file lengths | `formats/koala/variants_test.go` |
| NEOchrome | All four bitplanes, all 16 indices, fixed three-bit color expectations through PNG, screen edges, source immutability and malformed headers/files | `formats/neochrome/variants_test.go` |
| PNG export | Palette and direct color, alpha including transparent color values, nonzero bounds, 16-bit samples, correct data URL payload | `export_roundtrip_test.go` |
| Shared export API | Encoder registration/collisions, metadata ownership, concurrent registration/encoding, custom codecs/options, PNG compression, writer errors, no partial byte/data-URL results, animation selection and legacy compatibility | `encoder_test.go`, `encode_test.go`, `encode_example_test.go` |
| Extensible CLI export | Registry-driven output listing/help, custom encoder names and extension aliases, default suffixes, PNG fallback, animation selection and preservation of existing output on encoding failure | `cmd/picsetgo/export_test.go` |
| APNG and animated WebP | GIF disposal, alpha, timing, 16-bit samples, posters and browser decoding | `formats/all/animation_export_test.go`, `cmd/picsetgo-wasm/testdata/browser.html` |
| Metadata comparison | Ordered values, missing fields, ICC content and CLI reports | `metadata/diff_test.go`, `cmd/picsetgo/animation_diff_test.go` |
| GIF export | Frame pixels/order, delays and defaults, skipped nil frames, non-contiguous paletted source data, source immutability, direct-color quantization and invalid animations | `export_roundtrip_test.go` |
| GIF decoding | Global/local palettes, transparency, frame offsets and delays, four-pass interlacing, fragmented data blocks, independent four-frame fixtures, None/Background/Previous disposal through export, finite/absent loop extensions, second-frame excess-data fallback and every truncated animation prefix | `formats/gif/variants_test.go`, `formats/gif/robustness_test.go`, `formats/gif/animation_fixtures_test.go`, `testimgs/gif/README.md` |
| Amiga icons | 32-bit pointer boundaries, serialized image/raster fallback, selected-image fallback, every truncated prefix, malformed structures, signed positions, canvas pixel limits, wide valid canvases, word-aligned row padding, sparse/shifted plane selection, constant planes and exact PNG pixels | `formats/amigaicon/robustness_test.go`, `formats/amigaicon/variants_test.go`, `formats/amigaicon/limits_test.go`, `formats/amigaicon/planes_test.go` |
| Amiga color icons | NewIcon 7-bit mapping, zero runs, line resets/padding, 257-entry palette, GlowIcon bit-oriented PackBits at depths 1..8, palette inheritance, independent transparency, serialized boundaries, variant/state fallback, PNG/reader/CLI metadata and malformed sizes | `formats/amigaicon/newicon_test.go`, `formats/amigaicon/glowicon_test.go`, `formats/amigaicon/extensions_test.go`, `cmd/picsetgo/amigaicon_test.go` |
| Real file regressions | Four original Scalos NewIcon/GlowIcon files, three GLI DX10 BC1/BC2/BC3 textures, Pillow DXT5 with alpha, and a real incomplete DX10 header; independent full-image references, all four icon selected states, file/reader/PNG/CLI diagnostics and inherited-palette size | `real_fixtures_test.go`, `cmd/picsetgo/real_fixtures_test.go`, `testimgs/regression/README.md` |
| ANIM-5 | Delta skips/runs/literals across planes and columns, frame interleave, persistent palette changes, delays, input immutability and malformed containers/frames/deltas | `formats/iff/anim_test.go`, `formats/iff/anim_robustness_test.go` |
| IFF palette cycling and ANIM export | Mixed CRNG, CCRT and DRNG cycles, sparse cells, EHB half-bright registers, HAM6/HAM8 command playback, transparency and native chunk round trips, ANIM-5 export, 60 Hz timing and GIF disposal through the CLI | `formats/iff/ccrt_test.go`, `formats/iff/drng_test.go`, `formats/iff/ehb_cycle_test.go`, `formats/iff/ham_cycle_test.go`, `formats/iff/encoder_anim_test.go`, `cmd/picsetgo/anim_export_test.go` |
| ANIM-7 and ANIM-8 | 16- and 32-bit vertical deltas, partial columns, delta-first animations, full replacement frames, mixed methods through GIF export, truncated streams and oversized counts | `formats/iff/anim_word_test.go`, `formats/iff/anim_keyframe_test.go`, `formats/iff/anim_test.go` |
| Image limits | Exact pixel/byte limits, zero/negative inputs, addition/multiplication overflow and platform-dependent integer boundaries without large allocations | `internal/imagelimit/boundaries_test.go` |
| VDAT | Short/extended literal and repeat commands, vertical word order, color/mask planes, row padding and malformed command/chunk streams | `formats/iff/vdat_test.go` |
| Farbfeld | Full 16-bit RGBA precision through PNG export, transparent colors, row order, truncated input and allocation limits | `formats/farbfeld/precision_test.go` |
| DDS | Explicit row pitch, padding, invalid/truncated strides, alpha through PNG, multiple DXT1 blocks, clipped edges and equal-endpoint transparency | `formats/dds/stride_test.go`, `formats/dds/blocks_test.go` |
| DDS BC2/BC3 | Every DXT3 alpha nibble, four-color RGB with both endpoint orders, DXT5 interpolation modes/equal endpoints, packed indices across byte boundaries, PNG alpha/RGB preservation, multiple/clipped blocks, truncated prefixes and dimension limits | `formats/dds/dxt_alpha_test.go`, `formats/dds/fuzz_test.go`, `formats/stdimage/variants_test.go` |
| DDS DX10 | BC1/BC2/BC3 UNORM and sRGB pixels/PNG/metadata, straight/premultiplied/opaque alpha, 148-byte config boundary, header/block truncation, clipped edges, dimension/layout/format validation, base-mipmap warnings and standard-image/CLI integration | `formats/dds/dx10_test.go`, `formats/stdimage/dds_dx10_test.go`, `cmd/picsetgo/dds_dx10_test.go` |
| DDS BC4–BC7 and mipmaps | Legacy and DX10 BC4/5 channels, signed values, BC6H native half samples, BC7 alpha and sRGB, exact pixel and half-sample references for all BPTC modes, selected compressed and uncompressed levels, row alignment, truncated chains and CLI selection | `formats/dds/bc_test.go`, `formats/dds/bptc_test.go`, `formats/dds/mipmap_test.go`, `cmd/picsetgo/dds_dx10_test.go` |
| EPS | DOS TIFF section bounds, EPSI bit depths and row padding, malformed and missing previews, WASM conversion to PNG and browser error recovery | `formats/eps/decoder_test.go`, `cmd/picsetgo-wasm/eps_test.go`, `cmd/picsetgo-wasm/testdata/browser.html` |
| TIFF | Both byte orders, raw/Deflate images, 8/16-bit color and alpha through PNG, first-page behavior, malformed/unsupported data, allocation limits, signature collisions with raw screen lengths, metadata and CLI conversion | `formats/tiff/decoder_test.go`, `formats/all/all_test.go`, `cmd/picsetgo/main_test.go` |
| PlayStation TIM | All four color modes, CLUT and word/row ordering, RGB555/STP transparency, 24-bit row padding, first-palette selection, reserved flags, VRAM metadata, block alignment, truncation and size limits, eight real samples, signature precedence, CLI/PNG conversion and bounded fuzzing | `formats/tim/decoder_test.go`, `formats/tim/fuzz_test.go`, `formats/all/all_test.go`, `pipeline_test.go`, `cmd/picsetgo/main_test.go` |
| PlayStation 2 TIM2 | 4/8-bit indexed and 16/24/32-bit direct color, all three palette entry types, sequential/compound CSM1 and CSM2, alpha, both alignments, first-picture/palette/base-mipmap selection, user headers, truncated prefixes, malformed sizes and limits, signature precedence, CLI/PNG conversion and bounded fuzzing | `formats/tim2/decoder_test.go`, `formats/tim2/fuzz_test.go`, `formats/all/all_test.go`, `cmd/picsetgo/main_test.go` |
| WebP | Alpha through the public PNG pipeline, truncated headers, errors after valid configuration, mismatched canvas dimensions and pixel limits before decoding | `formats/webp/robustness_test.go` |
| CLI | Direct flag parsing, isolated invocation state, output failures, process exit codes/streams, JSON format list, info-only behavior, output format selection, default paths and conversion pixels | `cmd/picsetgo/main_test.go`, `cmd/picsetgo/run_test.go` |
| CLI diagnostics | JSON image metadata and still/animated frame counts, empty warning arrays, multiple decode warnings on stderr and in JSON, info flag precedence, inspection without exports, input errors and DXT3/DXT5-to-PNG pixels | `cmd/picsetgo/diagnostics_test.go` |
| Wails adapter | A browser-ready PNG with correct pixels and preserved file errors | `adapters/wails3/service_test.go` |
| QOI | All chunk types, initial cache contents, cache collisions and runs, wrapping deltas, alpha, truncation, end marker and invalid header fields | `formats/qoi/opcodes_test.go` |
| NetPBM | Plain/binary variants, row padding, binary whitespace bytes, header number validation, reordered/commented PAM headers, scaling/ranges and PAM alpha through PNG | `formats/netpbm/variants_test.go`, `formats/netpbm/headers_test.go` |
| TGA | All orientations with uncompressed/RLE pixels, direct/grayscale/palette alpha through PNG, maximum/invalid RLE packets, image IDs, palette offsets and malformed palettes | `formats/tga/regression_test.go`, `formats/tga/rle_variants_test.go` |
| PCX | RGB/paletted row padding, three-plane pixels, fallback palettes, maximum/escaped RLE runs, false palette markers, invalid headers/raster data and bounded fuzzing | `formats/pcx/robustness_test.go`, `formats/pcx/variants_test.go`, `formats/pcx/fuzz_test.go` |
| [DCX](formats/dcx.md) | Compact and full directories, independent PCX pages and palettes, invalid offsets and headers, page limits, header-only inspection, byte preservation during DPI edits and browser page selection | `formats/all/dcx_test.go`, `formats/stdimage/stdimage_test.go`, `metadata/dcx/adapter_test.go`, `cmd/picsetgo-wasm/main_test.go`, `cmd/picsetgo-wasm/testdata/browser.html` |
| Sixel | Repeats, all six pixel bits, color reselection/redefinition, overlays, band advances, transparent gaps, percentage rounding/range checks, overflow-sized color values, PNG pixels, malformed commands and bounded decoder fuzzing | `formats/sixel/commands_test.go`, `formats/sixel/colors_test.go`, `formats/sixel/bands_test.go`, `formats/sixel/fuzz_test.go` |
| XPM | Multi-character/space pixel codes, color selection, malformed hex fallback, transparency through PNG, header detection, incomplete rows/color tables, allocation limits and bounded fuzzing | `formats/xpm/variants_test.go`, `formats/xpm/colors_test.go`, `formats/xpm/fuzz_test.go` |

These complement the existing per-format tests, including BMP/ICO bitfields,
RLE, CORE headers and corruption handling. The registry list intentionally
names every bundled format: adding a new decoder should update its expected
entry and provide suitable decoding tests.

For a bounded DDS fuzz run (at most 4096 pixels and 1 MiB of input per case):

```sh
go test ./formats/dds -run '^$' -fuzz '^FuzzDecodeDDS$' -fuzztime=10s -parallel=2
```

The seed corpus includes DXT1, DXT3, both DXT5 alpha interpolation modes,
equal alpha endpoints, uncompressed RGBA and a truncated header. Successful
decodes must agree with header configuration; inputs must remain unchanged.
DX10 seeds additionally exercise BC1/BC2/BC3, sRGB, all four supported alpha
modes and a truncated extension. The 32-bit test binaries can be compiled
independently if a sandbox prevents executing 32-bit system calls.

For bounded Amiga classic/color icon fuzzing:

```sh
go test ./formats/amigaicon -run '^$' -fuzz '^FuzzDecodeColorIcon$' -fuzztime=10s -parallel=2
```

Inputs are capped at 1 MiB. Legacy gadget dimensions and candidate image offsets
are restricted to keep canvas allocations small. The corpus includes classic,
NewIcon normal/selected, raw/compressed GlowIcon and color fallback. Successful
color decodes must remain still images and decoding must leave input unchanged.

For bounded Sixel decoder fuzzing:

```sh
go test ./formats/sixel -run '^$' -fuzz '^FuzzDecodeSixel$' -fuzztime=30s -parallel=2
```

Each case has at most 4096 input bytes. Before decoding, an independent,
conservative scan counts potential literal columns, repeat expansion and band
advances. It limits stored runs to 4096 and the canvas to 16384 pixels,
including overlays and trailing blank bands. Large repeat counts are rejected
by the harness before any expansion; deterministic tests separately exercise
the decoder's production allocation limits. Seeds cover wrappers, raster
attributes, all pixel bits, blank/repeated columns, overlays, palette changes,
many bands, truncated commands and invalid/overflowing color numbers.
Successful decodes must have consistent metadata, binary alpha and unchanged
pixels after PNG export; all decodes must leave input unchanged and errors
must return no image. A short fuzz run is additional evidence, not exhaustive
validation.

## Regressions discovered by these tests

- GIF decoding discarded disposal, loop count and the global background, so
  re-exporting offset animation frames left stale pixels and changed playback.
  The decoder now retains these in metadata and the exporter passes them to
  Go's GIF encoder. Independent Pillow fixtures check displayed pixels through
  None/Background/Previous disposal, local palettes, transparent gaps and loops.

- A real Scalos GlowIcon selected state inherits a nine-color palette while
  storing `NumColors=0` in its own header. Bounds checks now use the inherited
  palette size, preventing a spurious warning and restoring selected fallback.
  Real corpus references and licenses are in
  [testimgs/regression](../testimgs/regression/README.md). Normal tests require
  no external decoder or network access.

- Sixel RGB percentages above 100 were scaled and converted to bytes without
  validation, wrapping colors or overflowing intermediate integer arithmetic.
  Each component is now range-checked before scaling; tests cover all three
  channels and both 32-bit and 64-bit integer boundaries.

- Amiga icon source planes were indexed by the destination plane number,
  and destination colors were limited to the source depth. Sparse/shifted
  `PlanePick` masks and higher `PlaneOnOff` bits therefore produced wrong
  colors. Source planes now map sequentially to picked destination bits;
  unpicked bits use `PlaneOnOff`. Masks requesting more planes than are
  stored are rejected before reading the raster.
- Amiga icon scanning was skipped when a saved pointer fell inside the file
  but addressed unrelated data. The serialized tail is now searched after
  all explicit image candidates fail.

- Amiga icons bounded the embedded bitmap but not the expanded gadget canvas.
  Large gadget dimensions or image offsets could cause excessive allocation
  or a 32-bit `image.NewRGBA` panic. The final canvas union now uses the shared
  pixel limit before allocation; narrow canvases with large coordinates remain
  supported and are checked through PNG export.

- Amiga icon image/raster pointer checks could overflow 32-bit integers,
  allowing out-of-file addresses through and causing slice-bound panics.
  Checks now subtract the required size before comparing the pointer;
  original memory addresses still use the serialized image/raster fallback.

- XPM ignored errors in the green and blue digits of short hex colors,
  producing partial colors from malformed specifications such as `#fGa`.
  All three digits are now validated together before selecting the color;
  invalid colors consistently use the existing opaque-black fallback.

- PCX checked for a trailing VGA palette in every image layout. An ordinary
  RGB sample with value 12 at the candidate marker position could therefore
  cause valid RGB raster bytes to be removed. Trailing VGA palette detection
  is now restricted to 8-bit, single-plane indexed images.
- NetPBM header numbers were read only up to the first nonnumeric character,
  accepting inputs such as `HEIGHT 1x`, `HEIGHT 1.5` or `MAXVAL 255x`. Width,
  height, maxval and PAM depth now require a complete integer value.
- Uncompressed DDS previously treated row padding as pixels in subsequent
  rows. The decoder now honors an explicit `DDSD_PITCH`, checks its size and
  total raster length, and keeps packed rows when the pitch flag is absent.
- Farbfeld previously discarded the low eight bits of every color and alpha
  channel. It now returns `image.NRGBA64` and preserves all 16 bits through PNG
  export, including very small alpha values and colors of transparent pixels.
  Callers should use the documented `image.Image` interface rather than assert
  `*image.NRGBA`.
- QOI's previous pixel starts opaque black, but its 64 cache entries start at
  zero, including alpha. Runs must also populate the cache. Invalid colorspace
  values are now rejected.
- PAM RGBA and TGA alpha pixels must expose straight color channels correctly
  to Go's image encoders. PAM RGBA and direct/grayscale TGA images now use
  `image.NRGBA`; TGA palette entries with alpha use `color.NRGBA`. Callers should
  use the documented `image.Image` interface rather than assert `*image.RGBA`.
- NetPBM magic and dimensions may share a line; reading and discarding the
  entire magic line lost those dimensions. Invalid textual samples and samples
  outside `0..maxval` now produce errors instead of wrapped colors.
- Overlong TGA RLE packets now produce an error instead of being silently cut
  to the image size. The pre-existing grayscale-alpha test now checks straight
  channel values with `color.NRGBAModel`.

Format references for the expected pixel behavior:

- [DEC Sixel RGB percentage ranges](https://manx-docs.org/mirror/vt100.net/docs/vt3xx-gp/chapter14.html)

- [Amiga Intuition Image plane selection](https://wiki.amigaos.net/wiki/Intuition_Images#Picking_Bitplanes_for_Image_Display)

- [DDS header and pitch](https://learn.microsoft.com/en-us/windows/win32/direct3ddds/dds-header)
- [Farbfeld specification](https://git.suckless.org/farbfeld/file/FORMAT.html)
- [QOI specification](https://qoiformat.org/qoi-specification.pdf)
- [NetPBM PAM specification](https://netpbm.sourceforge.net/doc/pam.html)
- [NetPBM PPM specification](https://netpbm.sourceforge.net/doc/ppm.html)

## Fuzzing

Run one target at a time:

```sh
go test ./formats/bmp -run '^$' -fuzz '^FuzzDecode$' -fuzztime=30s -parallel=2
go test ./formats/ico -run '^$' -fuzz '^FuzzDecode$' -fuzztime=30s -parallel=2
go test ./formats/qoi -run '^$' -fuzz '^FuzzDecode$' -fuzztime=30s -parallel=2
go test ./formats/tim -run '^$' -fuzz '^FuzzDecode$' -fuzztime=30s -parallel=2
go test ./formats/tim2 -run '^$' -fuzz '^FuzzDecode$' -fuzztime=30s -parallel=2
go test ./formats/pcx -run '^$' -fuzz '^FuzzDecode$' -fuzztime=30s -parallel=2
go test ./formats/xpm -run '^$' -fuzz '^FuzzDecode$' -fuzztime=30s -parallel=2
go test ./formats/iff -run '^$' -fuzz '^FuzzIFFParsers$' -fuzztime=30s -parallel=2
go test ./formats/iff -run '^$' -fuzz '^FuzzVDATParsers$' -fuzztime=30s -parallel=2
```

The QOI, PCX, TIM, TIM2 and XPM targets check successful decodes by exporting to PNG and
comparing all pixels after reading that PNG. The PCX and XPM targets also check
input immutability, error results and decoded bounds against the header.
Fuzz harnesses bound input sizes and output allocations; deterministic tests cover dimensions and arithmetic limits.
The IFF targets exercise the bitmap, ANIM, and VDAT parsers with bounded inputs;
they check parser results and input immutability without rendering large images.
A short successful fuzz run is additional evidence, not exhaustive validation.

## Useful next areas

- More GIF fixtures from independent animation applications; the original
  Pillow fixtures now cover disposal/compositing and later-frame compatibility.
- Longer Sixel fuzz runs and longer runs for the existing targets.
- More independently produced sample files and known expected images across
  formats. Round-trip export comparisons alone cannot detect a decoder that
  already produced the wrong colors.
- Keep running the full suite on 32-bit systems in CI; compilation alone
  does not verify runtime overflow behavior. The full suite has passed on
  this host with 32-bit x86 binaries:

  ```sh
  GOARCH=386 go test ./...
  ```

## JPEG XR

The package tests compare each native sample with the reference raster,
including hidden straight RGB at zero alpha, associated alpha, 16-bit integer
samples and HDR values. Lossless vectors also match their generated source
samples. Lossy results are compared exactly against the reference decoder's
reconstructed samples. For two lossy interleaved-alpha fixtures, the T.835
oracles use T.832 per-plane rounding. jxrlib rounds these alpha values one
8-bit unit or one representable HALF step higher at a subset of pixels.
The FLOAT fixtures reflect the encoder's selected mantissa precision. The
[fixture notes](../formats/jpegxr/testdata/README.md)
record the commands and reference formats.

The synthetic corpus uses jxrlib and the distinct ITU-T T.835 implementation.
Five jxrlib streams also matched the T.835 decoder. A local comparison against
jxrlib covered 24 unchanged ITU-T T.834 streams, including windowed images,
tiled 4:2:0/4:2:2 images, integer alpha and six native float cases. Four
additional T.834 files had an image byte count that ended one byte past
EOF. The parser rejected those counts, and the rasters matched once only
the container counts were corrected in temporary copies. The distributed
tests use synthetic images. The restricted ITU corpus stays outside this
repository. [T.834 test corpus](https://www.itu.int/rec/T-REC-T.834-201001-S/en),
[T.835 reference software](https://www.itu.int/rec/T-REC-T.835-201608-I/en).

Run the package and registry tests and check the CLI build without cgo.

```sh
CGO_ENABLED=0 go test ./formats/jpegxr ./formats/all ./formats/stdimage ./cmd/picsetgo
go test -race ./formats/jpegxr
for platform in linux freebsd darwin windows; do
    GOOS="$platform" GOARCH=amd64 CGO_ENABLED=0 go build \
        -o "/tmp/picsetgo-$platform" ./cmd/picsetgo
done
```

The bounded fuzz check uses two workers and ten seconds per target.

```sh
for target in FuzzJPEGXRContainer FuzzJPEGXRIFD FuzzCodestream FuzzDecode; do
    go test ./formats/jpegxr -run '^$' -fuzz "^${target}$" -fuzztime=10s -fuzzminimizetime=100ms -parallel=2
done
```

The decode benchmark loads input before timing and uses the PicSetGo byte
entry point. On an AMD Ryzen 7 7730U with Go 1.27.4 and `-cpu=1`, the median
of three runs was 25.2 ms and 8.65 MB allocated for 640×480 RGB 4:4:4,
and 147.6 ms and 33.77 MB for 1920×1080 RGB 4:2:0.
Storing coefficient planes at their native dimensions and decoding directly
into them reduced the 1080p allocation from 58.84 MB per image.

```sh
go test ./formats/jpegxr -run '^$' -bench '^BenchmarkDecode$' \
    -benchmem -benchtime=300ms -cpu=1 -count=3
```

## JPEG XL

The JPEG XL vectors compare every output sample of lossless RGBA8 and Gray16
with their inputs and a lossy VarDCT image with `djxl`. Tests also cover a
rotated 16-bit grayscale image, an official premultiplied-alpha vector,
header-only readers, split containers, malformed input and per-decode
allocation estimates. [Fixture notes](../formats/jpegxl/testdata/README.md)

The public decoder and `DecodeConfig` were also checked on 40 local
conformance corpus entries, including the level-5 aliases. The dimensions
and color model agreed in every case.
[Corpus revision](https://github.com/libjxl/conformance/tree/b1d0f990b03e57bf6d137c365cd5dc8b470b9191)

```sh
CGO_ENABLED=0 go test ./internal/gojxl/... ./formats/jpegxl ./formats/all ./formats/stdimage
go test -race ./formats/jpegxl ./formats/all ./formats/stdimage
go test ./formats/jpegxl -run '^$' -fuzz '^FuzzDecode$' -fuzztime=10s -fuzzminimizetime=100ms -parallel=2
go test ./formats/jpegxl -run '^$' -fuzz '^FuzzConfigJPEGXL$' -fuzztime=8s -fuzzminimizetime=100ms -parallel=2
```
