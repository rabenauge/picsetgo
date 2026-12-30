# Large photos, textures and encoder comparison, 2026-12-30

[Reproduce these runs](../testing.md#large-images-and-encoders) · [Earlier decoder comparison](2026-12-30-decoder-comparison.md)

The [four-library comparison](2026-12-30-decoder-history.md#large-files) also measures ImageMagick, libvips and Qt on these twelve files.

## Large file decoding

The largest gains on this photo were in PNG and progressive JPEG. At 24 MP,
progressive JPEG allocated 67.5 MB less per decode.
JP2 and J2K avoided 33.5 and 31.6 MB of copying respectively during
header checks. Entropy decoding in `go-jpeg2000` v1.5.12 remained the
main CPU cost. The single-scan JPEGs and DDS serve as controls.

| File | Before (ms) | After (ms) | Time change | Before (MB) | After (MB) |
|---|---:|---:|---:|---:|---:|
| jpeg-3840x2160.jpg | 71.5 | 63.0 | -11.9% | 12.5 | 12.5 |
| jpeg-4000x3000.jpg | 87.0 | 78.1 | -10.3% | 18.1 | 18.1 |
| jpeg-6000x4000.jpg | 180.8 | 147.6 | -18.3% | 36.0 | 36.0 |
| photo-4k.j2k | 3855.9 | 3589.9 | -6.9% | 625.5 | 593.9 |
| photo-4k.jp2 | 3630.4 | 3647.1 | +0.5% | 628.5 | 594.9 |
| progressive-3840x2160.jpg | 141.8 | 107.1 | -24.4% | 62.3 | 38.9 |
| progressive-4000x3000.jpg | 189.6 | 135.6 | -28.5% | 90.3 | 56.5 |
| progressive-6000x4000.jpg | 383.7 | 264.7 | -31.0% | 180.1 | 112.5 |
| rgb-metadata-4k.png | 244.4 | 154.3 | -36.9% | 34.0 | 33.3 |
| texture-dxt5.dds | 70.1 | 74.0 | +5.6% | 64.0 | 64.0 |
| texture-rgba.png | 435.5 | 327.2 | -24.9% | 64.9 | 64.1 |
| webp-4k.webp | 217.9 | 216.8 | -0.5% | 34.4 | 34.4 |

These are medians of three paired runs of `BenchmarkLarge`, alternating
which binary ran first. Each process measured one in-memory decode per
file with default limits, Go 1.27.5, one Go processor and Linux logical
CPU 3 on an AMD Ryzen 7 7730U. The reference was `523863a` with the same
benchmark harness. Negative percentages indicate shorter times. Small
changes can reflect machine load. MB measures total Go heap bytes allocated
per call divided by 1,000,000. Peak memory was not measured.
The control timings varied by up to 18%, so the short runs alone cannot
establish speedups for baseline JPEG, WebP or JPEG 2000.
Hashes of all twelve input files and complete decoded planes matched
between the builds, including JPEG padding and RGB under transparency.

A longer WebP check used five paired passes of seven decodes per binary
(`BENCH_FILTER=webp BENCHTIME=7x`). The median pass average fell from
238.6 to 214.3 ms per decode, a 10.2% reduction. All five updated passes
were faster than their paired reference.

### Optional JPEG 2000 profile

A separate experiment used [Go PGO](../testing.md#large-images-and-encoders)
with a profile from one 4K JP2 decode. On the corresponding raw J2K input,
the profiled binary allocated 488.6 MB per decode versus 593.9 MB for the
same code built without a profile. Median time across three paired runs
was 3.83 versus 4.08 seconds. The timing difference is small relative to
the variation between runs. This profile targets the same scene and does
not establish a general speedup. It is not included in default builds.

### Source files

The [fixture generator](../../scripts/large-images.sh) took centered crops
of the 7977 × 4986 digiKam background photograph without upscaling or tiling.
JPEG used 4:2:0 and quality 85. The 3840 × 2160 crops include a lossless
WebP, RGB PNG with a text comment, JP2 and a raw J2K stream. The
4000 × 4000 textures have a vertical alpha ramp. The source SHA-256 was
`457a618e9c6f2e46c7172de7f552961ce81091602ebe6a82fb09780beed383b9`.
The SHA-256 of the generated SHA256SUMS file was
`fa7bb149d9ad801c2d3dc70a5569299317e0b0a5880b8887adb163ba91d3d494`.
Codec and tool versions can affect the generated files.

## Encoding

On the opaque photo, PicSetGo and libvips had the shortest PNG times.
PicSetGo's PNG was smaller than libvips' output. JPEG quality was close
across the four writers. Lossless WebP was the slowest PicSetGo export
by a wide margin. It preserved all RGBA samples including hidden colors.
All three native WebP writers changed the hidden colors at their tested
settings. Other settings and other images may give different results.

The sources were a 1280 × 720 RGB crop and a 1024 × 1024 RGBA texture.
At zero alpha the driver supplied a repeating red ramp with green 73
and blue 191 so hidden color loss could be measured. Each writer received
the same straight samples. The native workers used RGB for opaque inputs.
Only opaque inputs went through JPEG. The comparison used ImageMagick
7.1.1, libvips 8.16.1 and Qt 6.8.2 on the same logical CPU.

Timing includes compression and in-memory output. It excludes process
startup, input preparation, interprocess transfer and verification. The
[driver](../../internal/encodercompare/main.go) decodes the final output
with Go's JPEG and PNG readers or `golang.org/x/image/webp`, then compares
every pixel. RGB PSNR is computed over all three straight 8-bit channels.
Higher values indicate smaller errors. An exact RGB match has zero
squared error. Quality numbers and compressor defaults are specific to
each library. Sizes include container overhead.

Median of 3 in-memory encodes after one warm-up. RGB PSNR includes transparent pixels.

JPEG and webp85 use quality 85. The webp mode requests lossless compression. Alpha and hidden RGB changes count pixels.

| Source | Mode | Encoder | ms | Bytes | RGB dB | Alpha changes | Hidden RGB changes |
|---|---|---|---:|---:|---:|---:|---:|
| photo | jpeg | PicSetGo | 19.61 | 147202 | 39.88 | 0 | 0 |
| photo | jpeg | ImageMagick | 7.34 | 143803 | 39.83 | 0 | 0 |
| photo | jpeg | libvips | 3.36 | 147364 | 39.91 | 0 | 0 |
| photo | jpeg | Qt | 2.32 | 147192 | 39.91 | 0 | 0 |
| photo | png | PicSetGo | 72.80 | 1167860 | exact | 0 | 0 |
| photo | png | ImageMagick | 330.92 | 1115423 | exact | 0 | 0 |
| photo | png | libvips | 68.49 | 1690230 | exact | 0 | 0 |
| photo | png | Qt | 243.30 | 1128950 | exact | 0 | 0 |
| photo | webp | PicSetGo | 5721.20 | 950588 | exact | 0 | 0 |
| photo | webp | ImageMagick | 397.75 | 825282 | exact | 0 | 0 |
| photo | webp | libvips | 378.63 | 825494 | exact | 0 | 0 |
| photo | webp | Qt | 370.12 | 824254 | exact | 0 | 0 |
| photo | webp85 | PicSetGo | 315.49 | 95102 | 32.10 | 0 | 0 |
| photo | webp85 | ImageMagick | 78.33 | 94180 | 32.17 | 0 | 0 |
| photo | webp85 | libvips | 77.03 | 94392 | 32.17 | 0 | 0 |
| photo | webp85 | Qt | 79.21 | 94180 | 32.17 | 0 | 0 |
| alpha | png | PicSetGo | 147.90 | 1489852 | exact | 0 | 0 |
| alpha | png | ImageMagick | 562.06 | 1414591 | exact | 0 | 0 |
| alpha | png | libvips | 124.73 | 1986181 | exact | 0 | 0 |
| alpha | png | Qt | 423.59 | 1427305 | exact | 0 | 0 |
| alpha | webp | PicSetGo | 5490.98 | 1390380 | exact | 0 | 0 |
| alpha | webp | ImageMagick | 440.57 | 1077644 | 28.95 | 0 | 4096 |
| alpha | webp | libvips | 443.03 | 1077856 | 28.95 | 0 | 4096 |
| alpha | webp | Qt | 431.94 | 1077746 | 28.95 | 0 | 4096 |
| alpha | webp85 | PicSetGo | 408.10 | 78794 | 26.85 | 0 | 4096 |
| alpha | webp85 | ImageMagick | 94.69 | 83398 | 26.33 | 0 | 4096 |
| alpha | webp85 | libvips | 93.01 | 83592 | 26.33 | 0 | 4096 |
| alpha | webp85 | Qt | 92.35 | 83304 | 26.33 | 473088 | 4096 |
