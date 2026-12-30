# Decoder comparison after both optimization rounds, 2026-12-30

[Photo at 512 × 512](#photo-at-512--512-in-milliseconds) · [Full HD](#photo-at-1920--1080-in-milliseconds) · [All 88 decoders](#test-corpus-in-microseconds) · [Large files](#large-files) · [Reproduction](../testing.md#decoder-performance)

This comparison ends at `5fc49cc`. The [updated run](2026-12-30-decoder-current.md) repeats the comparison on the same inputs. See the [subsequent decoder and preview measurements](2026-12-30-decoder-optimizations.md) for changes since that build.

At 1920 × 1080 the JPEG decode fell from 15.71 to 7.39 ms, essentially
tied with libvips at 7.37 ms. Qt took 4.50 ms. Lossless WebP fell from
28.06 to 19.43 ms, ahead of libvips and behind ImageMagick and Qt. PNG
fell from 22.28 to 16.45 ms. GIF was the only Full HD case in which
PicSetGo beat all three peers. TIFF took 9% longer than in the original
run. The short photo measurements are sensitive to machine load.

## What was measured

| Snapshot | PicSetGo source | Per-input times and validation |
|---|---|---|
| Original | `ebb7524` before decoder optimizations | [Original TSV](2026-12-30-decoder-comparison.tsv) |
| Previous | First optimization round, corresponding to `523863a` | [Previous TSV](2026-12-30-decoder-523863a.tsv) |
| Current | `5fc49cc` including the progressive JPEG, PNG, WebP and JPEG 2000 changes | [Current TSV](2026-12-30-decoder-5fc49cc.tsv) |

All three runs used the same 3,031 corpus inputs and 21 photo cases.
SHA-256, encoded sizes, decoded dimensions, frame counts, peer statuses,
loaders and sampled errors agreed for every input. For each file and library,
the driver measured seven in-memory decodes after one warm-up and took
the median. The tables report the median across three processes.
The [original run](2026-12-30-decoder-comparison.md) describes the photo
crops and [validation rules](../testing.md#measurement-and-validation).
The 16 × 16 pixel sample screens for differences and cannot prove that
every pixel is equal.

The host ran Linux amd64 on an AMD Ryzen 7 7730U with all workers pinned
to logical CPU 3. PicSetGo used Go 1.27.5, one Go processor and the
`libheif` tag. The [December 22 preview benchmark](2026-12-22-decoder-performance.md)
used a different corpus and has no per-file hashes for matching.

## How often was PicSetGo faster?

For the corpus, count one result per decoder where the median of
peer time divided by PicSetGo time exceeds 1 on matched files.
For the photos, count individual format and size combinations.
Counts follow the order **original → previous → current**. The denominator
is the number with comparable output for that peer.

| Peer | Corpus decoders | Photo cases | Matched files across both suites |
|---|---:|---:|---:|
| ImageMagick 7.1.1-43 Q16 | 18 → 19 → 20 of 23 | 6 → 6 → 8 of 17 | 337 |
| libvips 8.16.1 | 28 → 28 → 28 of 29 | 11 → 13 → 14 of 19 | 372 |
| Qt 6.8.2 | 27 → 27 → 28 of 32 | 4 → 5 → 4 of 19 | 404 |

At least one peer matched 474 of the 3,052 inputs across 36 formats.
libvips used ImageMagick for 216 of its 372 matched files. Most fixtures
are small and many exercise rare variants. These counts give equal weight
to close calls and large differences. They do not predict performance on
a folder of photographs. In particular, JPEG 2000 is still substantially
slower on photos than the three peers, and all three peers were faster
on the matched HEIC fixtures.

## Checks with alternating builds

The historical runs occurred at different times. In particular, 84 of
88 corpus medians were lower in the latest run than in the previous one,
even for many unchanged decoders. To check for load effects, the following
measurements used freshly built binaries from the three commits on the
same CPU. The order rotated over three passes so each build went first
once. Each format used the same pre-encoded buffer, one warm-up and at
least seven measured calls over at least one second per pass. The table
gives the median of the three pass medians in milliseconds. MB is the
median of total Go heap bytes allocated per call in each pass divided by
one million. The JPEG 2000 inputs were 512 × 512 and the others were
1920 × 1080. The MB column follows the same commit order.

| Format | ebb7524 | 523863a | 5fc49cc | vs original | vs previous | MB per decode |
|---|---:|---:|---:|---:|---:|---:|
| jpeg | 15.962 | 9.363 | 7.843 | -50.9% | -16.2% | 3.18 → 3.17 → 3.17 |
| png | 23.274 | 18.369 | 16.133 | -30.7% | -12.2% | 8.46 → 8.41 → 8.41 |
| webp | 29.176 | 33.072 | 21.273 | -27.1% | -35.7% | 9.90 → 8.32 → 8.32 |
| tga | 5.206 | 3.801 | 3.641 | -30.1% | -4.2% | 14.53 → 8.30 → 8.30 |
| jp2 | 107.246 | 116.083 | 105.555 | -1.6% | -9.1% | 34.48 → 21.89 → 20.85 |
| j2k | 110.454 | 110.427 | 104.649 | -5.3% | -5.2% | 33.86 → 21.27 → 20.62 |

The repeated measurements support shorter decode times for JPEG, PNG,
lossless WebP and TGA relative to the original build. They also show a
substantial drop in allocated bytes for JPEG 2000, with smaller, less
conclusive timing changes. Treat the size of the improvements as
workload-dependent. For example, the Full HD JPEG is a baseline image
and does not exercise the new progressive path. Full plane hashes
matched across all three builds for 129 inputs from these six formats.

A [separate replay of all 88 decoders](2026-12-30-decoder-replay.tsv)
used the same 3,031 corpus files with only PicSetGo running. The original
and current binaries alternated which ran first in three paired passes.
Each pass timed seven calls after a warm-up. The TSV gives the median
across files after taking each file's median across passes, in nanoseconds.

The short cases varied substantially. For example, the historical
NeoChrome increase of 46.9% reversed to a 22.5% decrease on replay.
The 20 JPEG fixtures took 31.17 µs versus 25.45 µs originally in this
check, and 51 PNG fixtures took 16.61 versus 13.16 µs. These results
warrant caution about small inputs even when larger photos decode faster.
The eight WebP fixtures took less time in both comparisons, but the
replay showed a much smaller reduction of 24.5%.

## Large files

The twelve [large inputs](2026-12-30-large-images.md) are separate from
the historical 3,052 cases. The first two columns are the earlier Go-only
medians for the two indicated builds. The remaining columns are the new
four-library run in milliseconds. Both measurements used identical files.
The new run used the same workers as the main suite, with three timed
decodes after a warm-up in each of three passes. See the [large-file TSV](2026-12-30-decoder-large.tsv)
for hashes, loaders, validation and nanosecond timings. The two columns
for `5fc49cc` illustrate run-to-run and harness variation for the same
decoder code. † marks an ImageMagick fallback.

| File | Old 523863a | Old 5fc49cc | PicSetGo now | ImageMagick | libvips | Qt |
|---|---:|---:|---:|---:|---:|---:|
| jpeg-3840x2160.jpg | 71.5 | 63.0 | 57.8 | 41.8 | 35.3 | 24.2 |
| jpeg-4000x3000.jpg | 87.0 | 78.1 | 77.6 | 53.9 | 46.6 | 36.0 |
| jpeg-6000x4000.jpg | 180.8 | 147.6 | 142.8 | 107.5 | 90.8 | 67.8 |
| photo-4k.j2k | 3855.9 | 3589.9 | 3685.7 | 1317.5 | 1892.9 | 1097.8 |
| photo-4k.jp2 | 3630.4 | 3647.1 | 3748.2 | 1110.4 | 1899.9 | 1087.3 |
| progressive-3840x2160.jpg | 141.8 | 107.1 | 106.5 | 81.7 | 78.5 | 71.9 |
| progressive-4000x3000.jpg | 189.6 | 135.6 | 137.9 | 103.5 | 107.4 | 91.4 |
| progressive-6000x4000.jpg | 383.7 | 264.7 | 279.2 | 228.0 | 203.1 | 191.6 |
| rgb-metadata-4k.png | 244.4 | 154.3 | 158.0 | 145.5 | 173.3 | 112.6 |
| texture-dxt5.dds | 70.1 | 74.0 | 79.3 | 187.5 | 307.2† | 142.1 |
| texture-rgba.png | 435.5 | 327.2 | 314.9 | 313.0 | 370.2 | 247.2 |
| webp-4k.webp | 217.9 | 216.8 | 210.3 | 102.6 | 142.5 | 89.2 |

All twelve inputs passed the sample checks with all three peers.
PicSetGo led on the DXT5 texture. On the RGBA texture, its 314.9 ms was
close to ImageMagick's 313.0 ms. Qt recorded the shortest median for
the other eleven inputs. For progressive JPEG at 24 MP, PicSetGo took
279.2 ms against Qt's 191.6 ms. For 4K JP2, PicSetGo took 3.75 seconds
against Qt's 1.09 seconds. The fixed-size 1080p JPEG result should not
be extrapolated to larger, non-repeating photos.

## Reading the comparison tables

Negative changes mean shorter decode times. Percentages use unrounded medians.
Peer times run from original to current. A dash means no comparable result.
† marks libvips measurements that include an ImageMagick fallback.

## Photo at 512 × 512 in milliseconds

### PicSetGo

| Format | Original | Previous | Current | vs original | vs previous |
|---|---:|---:|---:|---:|---:|
| avif | 2.629 | 3.005 | 2.386 | -9.2% | -20.6% |
| bmp | 0.708 | 0.627 | 0.556 | -21.6% | -11.3% |
| dds | 3.338 | 3.560 | 3.452 | +3.4% | -3.0% |
| gif | 1.335 | 1.548 | 1.242 | -6.9% | -19.7% |
| j2k | 103.718 | 116.592 | 97.923 | -5.6% | -16.0% |
| jp2 | 101.214 | 107.370 | 98.395 | -2.8% | -8.4% |
| jpeg | 2.103 | 1.230 | 1.079 | -48.7% | -12.3% |
| openexr | 18.098 | 22.300 | 18.350 | +1.4% | -17.7% |
| png | 4.945 | 3.732 | 3.355 | -32.2% | -10.1% |
| qoi | 0.990 | 1.053 | 0.882 | -11.0% | -16.2% |
| tga | 0.648 | 0.864 | 0.638 | -1.5% | -26.2% |
| tiff | 4.040 | 4.642 | 4.116 | +1.9% | -11.3% |
| webp | 5.134 | 5.934 | 3.634 | -29.2% | -38.8% |

### Matched peer results

| Format | PicSetGo now | ImageMagick | libvips | Qt |
|---|---:|---:|---:|---:|
| avif | 2.386 | 1.960 → 2.042 | 5.187 → 5.223 | 1.990 → 1.861 |
| bmp | 0.556 | 0.373 → 0.390 | 2.998 → 2.681† | 5.637 → 5.186 |
| gif | 1.242 | 2.234 → 2.230 | 1.912 → 2.018 | 1.489 → 1.511 |
| j2k | 97.923 | 27.031 → 27.479 | 26.004 → 26.087 | 24.643 → 24.339 |
| jp2 | 98.395 | 27.269 → 27.805 | 25.863 → 26.863 | 24.812 → 25.720 |
| jpeg | 1.079 | 2.028 → 1.921 | 1.244 → 1.347 | 0.820 → 0.763 |
| png | 3.355 | 2.834 → 2.856 | 4.368 → 4.150 | 2.865 → 2.980 |
| qoi | 0.882 | 1.790 → 1.828 | 3.110 → 3.301† | 0.742 → 0.757 |
| tga | 0.638 | — | 5.080 → 5.068† | 0.202 → 0.203 |
| tiff | 4.116 | 4.216 → 4.140 | 3.341 → 3.137 | 1.863 → 1.832 |
| webp | 3.634 | 2.129 → 2.140 | 6.067 → 5.921 | 2.629 → 2.629 |

## Photo at 1920 × 1080 in milliseconds

### PicSetGo

| Format | Original | Previous | Current | vs original | vs previous |
|---|---:|---:|---:|---:|---:|
| bmp | 4.392 | 4.312 | 4.023 | -8.4% | -6.7% |
| gif | 8.787 | 9.342 | 8.827 | +0.5% | -5.5% |
| jpeg | 15.714 | 9.549 | 7.387 | -53.0% | -22.6% |
| png | 22.284 | 18.016 | 16.452 | -26.2% | -8.7% |
| qoi | 5.917 | 6.291 | 5.755 | -2.7% | -8.5% |
| tga | 4.361 | 4.163 | 4.109 | -5.8% | -1.3% |
| tiff | 13.725 | 15.722 | 14.954 | +9.0% | -4.9% |
| webp | 28.062 | 40.091 | 19.429 | -30.8% | -51.5% |

### Matched peer results

| Format | PicSetGo now | ImageMagick | libvips | Qt |
|---|---:|---:|---:|---:|
| bmp | 4.023 | 3.079 → 3.280 | 21.739 → 21.433† | 8.813 → 9.016 |
| gif | 8.827 | 16.030 → 16.312 | 11.762 → 11.927 | 11.108 → 11.340 |
| jpeg | 7.387 | 7.795 → 7.760 | 6.871 → 7.372 | 4.376 → 4.498 |
| png | 16.452 | 15.943 → 15.723 | 22.760 → 22.506 | 13.242 → 13.290 |
| qoi | 5.755 | 12.039 → 12.262 | 22.758 → 23.128† | 4.528 → 4.674 |
| tga | 4.109 | — | 37.645 → 38.206† | 1.645 → 1.625 |
| tiff | 14.954 | 19.173 → 19.815 | 11.396 → 11.985 | 7.535 → 8.221 |
| webp | 19.429 | 13.467 → 13.588 | 25.245 → 25.392 | 12.702 → 13.132 |

## Test corpus in microseconds

### PicSetGo

| Decoder | Files | Original | Previous | Current | vs original | vs previous |
|---|---:|---:|---:|---:|---:|---:|
| acbm | 12 | 7.35 | 8.30 | 7.56 | +2.8% | -8.9% |
| amigaicon | 71 | 2.32 | 2.83 | 2.11 | -9.0% | -25.2% |
| ani | 10 | 24.52 | 31.53 | 29.64 | +20.9% | -6.0% |
| anim | 45 | 10.38 | 14.29 | 10.43 | +0.5% | -27.0% |
| artstudio | 43 | 51.43 | 55.04 | 48.96 | -4.8% | -11.0% |
| astc | 14 | 2.13 | 2.60 | 2.40 | +12.7% | -7.5% |
| atari8-scr | 8 | 42.65 | 50.08 | 43.27 | +1.4% | -13.6% |
| avif | 14 | 332.60 | 416.97 | 299.92 | -9.8% | -28.1% |
| basis | 2 | 6.22 | 6.44 | 5.99 | -3.7% | -7.1% |
| bclim | 1 | 2.19 | 5.72 | 2.26 | +3.2% | -60.4% |
| bflim | 1 | 10.87 | 12.31 | 11.25 | +3.5% | -8.6% |
| blp | 1 | 3.89 | 2.21 | 2.05 | -47.2% | -6.8% |
| bmp | 77 | 4.89 | 5.86 | 5.13 | +4.9% | -12.5% |
| bntx | 2 | 9.34 | 10.85 | 9.10 | -2.5% | -16.1% |
| bti | 4 | 3.40 | 3.82 | 4.25 | +25.2% | +11.2% |
| cameraraw | 2 | 1,936.96 | 3,167.53 | 1,954.79 | +0.9% | -38.3% |
| ctpk | 1 | 3.87 | 3.74 | 3.85 | -0.5% | +2.9% |
| cur | 4 | 7.75 | 10.53 | 8.20 | +5.7% | -22.1% |
| dcx | 3 | 11.05 | 14.10 | 13.01 | +17.8% | -7.7% |
| dds | 183 | 4.61 | 5.93 | 4.70 | +2.0% | -20.8% |
| deep | 7 | 4.77 | 5.61 | 4.95 | +3.8% | -11.8% |
| degas | 60 | 87.13 | 99.76 | 88.71 | +1.8% | -11.1% |
| doodle | 31 | 51.42 | 53.40 | 48.74 | -5.2% | -8.7% |
| eps | 7 | 6.90 | 7.18 | 6.84 | -0.9% | -4.7% |
| farbfeld | 7 | 4.05 | 4.95 | 4.52 | +11.7% | -8.7% |
| fits | 1 | 27.04 | 56.49 | 30.60 | +13.2% | -45.8% |
| gemimg | 3 | 4.45 | 4.98 | 4.37 | -1.8% | -12.3% |
| gif | 21 | 17.56 | 20.39 | 15.02 | -14.5% | -26.3% |
| gim | 27 | 2.69 | 4.00 | 2.71 | +1.1% | -32.1% |
| gnf | 1 | 5.01 | 7.25 | 5.26 | +5.0% | -27.5% |
| gtx | 3 | 5.90 | 9.04 | 5.75 | -2.5% | -36.4% |
| gvr | 13 | 2.12 | 2.58 | 2.07 | -2.4% | -19.5% |
| gxt | 1 | 4.59 | 3.47 | 2.65 | -42.3% | -23.7% |
| heic | 4 | 1,692.45 | 1,875.20 | 1,717.86 | +1.5% | -8.4% |
| icns | 14 | 5.32 | 5.30 | 4.85 | -8.7% | -8.5% |
| ico | 63 | 8.16 | 10.09 | 8.16 | +0.1% | -19.1% |
| ilbm | 1328 | 9.94 | 12.20 | 10.10 | +1.7% | -17.2% |
| j2k | 4 | 306.45 | 284.07 | 233.96 | -23.7% | -17.6% |
| jp2 | 4 | 142.24 | 241.29 | 142.11 | -0.1% | -41.1% |
| jpeg | 20 | 41.36 | 50.91 | 35.06 | -15.2% | -31.1% |
| jpegls | 8 | 9.43 | 10.80 | 9.89 | +4.9% | -8.4% |
| jpegxl | 6 | 573.07 | 707.05 | 556.17 | -2.9% | -21.3% |
| jpegxr | 40 | 246.60 | 301.94 | 237.61 | -3.6% | -21.3% |
| koala | 30 | 61.44 | 66.59 | 59.02 | -3.9% | -11.4% |
| krita | 3 | 33.81 | 28.16 | 26.17 | -22.6% | -7.1% |
| ktx1 | 88 | 3.53 | 4.34 | 3.45 | -2.3% | -20.6% |
| ktx2 | 6 | 11.63 | 14.61 | 11.94 | +2.7% | -18.2% |
| macpaint | 2 | 252.65 | 379.21 | 256.92 | +1.7% | -32.3% |
| mpo | 2 | 11.07 | 19.64 | 16.59 | +49.9% | -15.5% |
| neochrome | 14 | 55.90 | 88.73 | 82.11 | +46.9% | -7.5% |
| netpbm | 40 | 7.53 | 8.44 | 6.37 | -15.4% | -24.5% |
| openexr | 40 | 16.67 | 24.54 | 17.68 | +6.1% | -27.9% |
| openraster | 10 | 74.66 | 129.55 | 86.00 | +15.2% | -33.6% |
| pbm | 27 | 17.28 | 21.89 | 17.99 | +4.1% | -17.8% |
| pcx | 23 | 7.17 | 7.50 | 5.68 | -20.8% | -24.3% |
| phm | 5 | 4.99 | 6.09 | 5.96 | +19.5% | -2.2% |
| pkm | 12 | 2.25 | 2.42 | 2.16 | -3.7% | -10.5% |
| png | 51 | 11.67 | 16.16 | 12.32 | +5.6% | -23.7% |
| psd | 7 | 5.18 | 5.34 | 4.39 | -15.3% | -17.8% |
| pvr | 82 | 3.00 | 3.85 | 2.97 | -0.9% | -22.8% |
| pxr | 10 | 2.30 | 2.47 | 2.23 | -3.0% | -9.5% |
| qoi | 19 | 3.93 | 5.18 | 4.19 | +6.6% | -19.1% |
| radiance | 24 | 6.89 | 10.80 | 8.61 | +24.9% | -20.3% |
| rgb8 | 2 | 4.08 | 5.34 | 4.15 | +1.7% | -22.3% |
| rgbn | 1 | 4.42 | 5.31 | 4.48 | +1.3% | -15.7% |
| sct | 3 | 2.31 | 4.31 | 2.34 | +1.3% | -45.6% |
| ser | 4 | 3.04 | 4.68 | 2.69 | -11.2% | -42.4% |
| sgi | 8 | 2.23 | 2.34 | 2.18 | -2.0% | -6.6% |
| sixel | 39 | 4.12 | 5.20 | 4.14 | +0.5% | -20.4% |
| softimagepic | 4 | 2.61 | 2.92 | 3.31 | +26.9% | +13.4% |
| sunras | 9 | 2.06 | 2.42 | 2.08 | +1.0% | -13.7% |
| tex0 | 3 | 2.04 | 4.71 | 2.21 | +8.3% | -53.0% |
| tga | 36 | 5.87 | 7.23 | 5.99 | +2.1% | -17.2% |
| tiff | 30 | 8.59 | 9.72 | 8.04 | -6.4% | -17.3% |
| tim | 39 | 4.25 | 5.29 | 4.59 | +8.0% | -13.3% |
| tim2 | 34 | 3.57 | 5.00 | 3.56 | -0.4% | -28.9% |
| tpl | 2 | 4.28 | 4.54 | 3.21 | -25.1% | -29.4% |
| txtr | 6 | 4.84 | 7.02 | 5.72 | +18.0% | -18.6% |
| vtf | 36 | 3.95 | 4.78 | 3.92 | -0.9% | -18.0% |
| wbmp | 4 | 3.72 | 6.10 | 3.42 | -8.0% | -43.9% |
| webp | 8 | 89.65 | 23.11 | 18.86 | -79.0% | -18.4% |
| xbm | 13 | 11.20 | 12.93 | 11.34 | +1.3% | -12.3% |
| xisf | 8 | 19.13 | 25.00 | 18.84 | -1.5% | -24.6% |
| xpm | 27 | 6.33 | 7.62 | 6.41 | +1.3% | -15.9% |
| xtx | 7 | 5.34 | 7.62 | 5.03 | -5.8% | -34.0% |
| xvr | 22 | 2.34 | 2.73 | 2.44 | +3.9% | -11.0% |
| xwd | 10 | 4.81 | 5.72 | 4.93 | +2.6% | -13.7% |
| zxspectrum-scr | 10 | 58.52 | 58.51 | 61.26 | +4.7% | +4.7% |

### Matched peer results

Each peer cell gives **old → current µs · current ratio · matched files**.
The ratio is the median of peer time divided by PicSetGo time on each
matched input. Above 1× favors PicSetGo. PicSetGo's time column covers
all files, including those with no peer match. Only decoders with at
least one matched input appear below.

| Format | PicSetGo now | ImageMagick | libvips | Qt |
|---|---:|---:|---:|---:|
| amigaicon | 2.11 | 32.40 → 32.04 · 1.06× · 1 | 163.88 → 171.76 · 5.69× · 1 | 74.49 → 72.36 · 2.40× · 1 |
| avif | 299.92 | 317.62 → 316.39 · 1.09× · 12 | 346.47 → 334.49 · 1.11× · 12 | 76.06 → 74.05 · 0.25× · 14 |
| bmp | 5.13 | 23.91 → 23.83 · 4.64× · 65 | 147.67 → 149.88 · 28.80× · 65† | 61.87 → 62.56 · 12.36× · 60 |
| cur | 8.20 | — | 139.90 → 146.16 · 40.75× · 1† | 61.58 → 59.40 · 16.56× · 1 |
| dcx | 13.01 | — | 177.10 → 176.60 · 12.83× · 2† | — |
| dds | 4.70 | 693.80 → 715.26 · 1.81× · 2 | 1,230.51 → 1,235.69 · 3.13× · 2† | 869.71 → 875.70 · 8.28× · 2 |
| farbfeld | 4.52 | 19.40 → 19.88 · 4.39× · 7 | 142.98 → 147.99 · 32.11× · 7† | — |
| gif | 15.02 | 25.07 → 25.87 · 1.87× · 14 | 190.51 → 183.75 · 7.60× · 5 | 12.00 → 12.19 · 0.65× · 5 |
| heic | 1,717.86 | 512.91 → 525.59 · 0.30× · 3 | 519.83 → 517.26 · 0.30× · 3 | 256.50 → 274.31 · 0.16× · 3 |
| icns | 4.85 | — | — | 147.03 → 148.37 · 20.52× · 6 |
| ico | 8.16 | — | 151.50 → 153.05 · 20.14× · 18† | 71.94 → 72.59 · 8.76× · 25 |
| j2k | 233.96 | 129.11 → 130.92 · 0.95× · 2 | 257.34 → 259.25 · 1.36× · 4 | 188.15 → 171.25 · 0.96× · 4 |
| jp2 | 142.11 | 57.92 → 59.19 · 0.38× · 4 | 275.26 → 243.63 · 1.71× · 4 | 175.47 → 171.09 · 1.12× · 4 |
| jpeg | 35.06 | 36.57 → 36.37 · 1.19× · 20 | 216.69 → 216.44 · 6.91× · 20 | 58.52 → 58.65 · 1.81× · 20 |
| jpegxl | 556.17 | — | 677.78 → 673.68 · 1.52× · 5 | 552.79 → 566.02 · 1.04× · 4 |
| mpo | 16.59 | 37.13 → 36.62 · 2.73× · 2 | 231.65 → 209.57 · 15.61× · 2 | 57.32 → 57.76 · 4.29× · 2 |
| netpbm | 6.37 | 23.61 → 24.66 · 4.12× · 32 | 146.02 → 150.66 · 25.84× · 30† | 66.77 → 71.18 · 14.50× · 26 |
| openexr | 17.68 | — | — | 67.95 → 68.31 · 4.54× · 9 |
| openraster | 86.00 | — | — | 203.56 → 205.39 · 2.94× · 2 |
| pcx | 5.68 | 28.56 → 29.36 · 4.47× · 9 | 154.73 → 155.45 · 25.89× · 9† | 55.99 → 57.10 · 10.99× · 13 |
| png | 12.32 | 35.27 → 35.33 · 2.85× · 51 | 183.54 → 180.69 · 15.40× · 51 | 71.05 → 70.15 · 5.80× · 51 |
| psd | 4.39 | 26.56 → 27.01 · 5.68× · 6 | 187.02 → 190.10 · 35.26× · 4† | 65.20 → 68.50 · 14.92× · 7 |
| pxr | 2.23 | — | — | 46.60 → 48.26 · 22.06× · 4 |
| qoi | 4.19 | 19.03 → 19.49 · 4.62× · 19 | 139.24 → 143.04 · 34.70× · 19† | 46.42 → 46.29 · 11.00× · 19 |
| radiance | 8.61 | — | 245.09 → 237.22 · 15.65× · 1 | — |
| sct | 2.34 | — | — | 59.91 → 59.44 · 26.97× · 1 |
| sgi | 2.18 | 23.18 → 23.38 · 11.20× · 6 | 152.81 → 152.84 · 73.66× · 6† | 55.86 → 56.22 · 25.78× · 7 |
| softimagepic | 3.31 | — | — | 36.02 → 36.70 · 10.71× · 1 |
| sunras | 2.08 | 23.42 → 24.05 · 12.06× · 3 | 149.75 → 150.66 · 73.66× · 3† | 55.36 → 55.53 · 28.73× · 5 |
| tga | 5.99 | — | 144.78 → 146.46 · 23.32× · 24† | 40.87 → 41.41 · 7.14× · 20 |
| tiff | 8.04 | 38.05 → 37.27 · 4.65× · 26 | 278.94 → 270.64 · 38.53× · 30 | 19.93 → 20.14 · 2.99× · 29 |
| tim2 | 3.56 | 19.05 → 19.40 · 6.63× · 13 | 144.18 → 145.99 · 51.09× · 2† | — |
| wbmp | 3.42 | — | — | 8.55 → 9.04 · 2.75× · 4 |
| webp | 18.86 | 51.65 → 50.65 · 2.83× · 5 | 304.35 → 281.05 · 15.68× · 5 | 63.93 → 61.11 · 3.41× · 5 |
| xbm | 11.34 | 24.83 → 25.22 · 2.57× · 6 | 147.99 → 152.33 · 15.26× · 6† | 72.11 → 71.01 · 6.74× · 7 |
| xpm | 6.41 | 20.97 → 21.22 · 3.29× · 12 | 145.09 → 146.74 · 22.15× · 12† | 69.38 → 70.12 · 10.76× · 24 |
