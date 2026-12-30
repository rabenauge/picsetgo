# Decoder comparison, 2026-12-30

[Reproduce the benchmark](../testing.md#decoder-performance) · [Per-file measurements](2026-12-30-decoder-comparison.tsv)

See the [three-build comparison](2026-12-30-decoder-history.md) for updated measurements and changes by decoder.

## PicSetGo before and after optimization

The largest change was in baseline JPEG. Decoding the 1920 × 1080 photo
took about half the time. JPEG 2000 used about 12 MiB less Go heap per
decode. WebP's main improvement was a reduction in allocated bytes.
Its time difference was within the variation between passes.

| Decoder | Pixels | Before (ms) | After (ms) | Time saved | Before (MB) | After (MB) |
|---|---|---:|---:|---:|---:|---:|
| JPEG, quality 85 | 1920 × 1080 | 15.855 | 7.570 | 52.3% | 3.18 | 3.17 |
| TGA, 24-bit | 1920 × 1080 | 5.009 | 3.375 | 32.6% | 14.53 | 8.30 |
| PNG, RGB8 | 1920 × 1080 | 23.298 | 16.381 | 29.7% | 8.46 | 8.41 |
| WebP, lossless | 1920 × 1080 | 28.281 | 28.094 | 0.7% | 9.90 | 8.32 |
| JP2 | 512 × 512 | 107.091 | 99.845 | 6.8% | 34.48 | 21.89 |
| J2K | 512 × 512 | 104.787 | 100.685 | 3.9% | 33.86 | 21.27 |

These measurements compare `ebb7524` with the optimized working tree.
Both binaries ran on logical CPU 3 with Go 1.27.5, `libheif` enabled
and one Go processor. Each read the same pre-encoded buffer through
`DecodeWithLimits` with default limits. Five paired passes alternated
which binary ran first. Each pass warmed up the decoder, then measured
individual calls for at least one second and at least seven samples.
The table reports the median of those five medians. MB means one million
bytes allocated on the Go heap per call, averaged within each pass.
It does not measure peak memory. The small timing changes for JP2 and
J2K are less conclusive than the allocation savings.

- The baseline 4:2:0 JPEG reader skips work for zero coefficients and
  fills constant blocks directly. The RGB8 PNG reader expands color while
  reversing the row filters. PNG allocations fell from about 1,353 to 20
  per decode on this photo.
- TGA and WebP avoid a full input copy during XPM probing. Left-origin
  TGA rows have dedicated conversion loops. Simple lossless WebP passes
  the bounded VP8L payload directly to the decoder.
- For 8-bit JP2 and J2K, integer output avoids intermediate floating-point
  planes. Entropy decoding remains the main cost.

A repeat of the four-library comparison preserved the input identifiers,
dimensions, frame counts, peer statuses, loaders and sampled errors across
all 3,052 inputs. Full raster checks also matched for 129 benchmark inputs
and 430 files from the repository and Go image fixtures. The Go-only
[photo benchmark](../testing.md#decoder-performance) uses the same encoded
workloads and reports time and allocations without requiring native workers.

## Original comparison against other libraries

The peer tables below and the linked TSV record the original baseline
before optimization. The paired measurements above control for changes
in machine load between separate runs. Use the fixed-size photo for pixel
throughput comparisons. Small fixtures emphasize header parsing and setup.

## Coverage and conditions

At least one peer produced comparable output on 474 of 3,052 inputs.
The remaining inputs still have PicSetGo measurements. Many fixtures exercise
unusual encodings, small edge cases or retro formats, including 1,328 ILBM
files. Avoid computing an overall winner from this distribution.

| Peer | Version | Matched formats | Matched inputs |
|---|---|---:|---:|
| ImageMagick | 7.1.1-43 Q16 | 23 | 337 |
| libvips | 8.16.1 | 29 | 372 |
| Qt | 6.8.2 | 32 | 404 |

- Linux amd64, AMD Ryzen 7 7730U, all processes pinned to logical CPU 3.
  PicSetGo at `ebb7524` used Go 1.27.5 with `libheif` 1.23.7 enabled.
  Qt had the Qt image format plugins 6.8.2 and KDE image formats 6.13.0.
  libvips delegated 216 of its 372 matched inputs to ImageMagick.
- The corpus contains 3,031 successful byte-decoder fixtures. The 21 photo
  files use the repository's 512 × 512 blackbuck image and a tiled crop
  at 1920 × 1080. PicSetGo encoded the images with default settings except
  JPEG quality 85. The larger image repeats content and can compress well.
- Each entry is the median of three process runs, each with a warm-up and
  seven timed decodes of the same bytes. Formats, hashes, sizes and output
  dimensions matched across runs. Times cover automatic detection and
  decoding to each library's own pixel representation. See the
  [measurement and validation rules](../testing.md#measurement-and-validation).
- Treat small differences as inconclusive. The 16 × 16 pixel sample screens
  for major differences. It cannot establish pixel identity, precision,
  color management, auxiliary image selection or metadata equivalence.
  A missing timing can also reflect a plugin, a missing filename hint or
  an excluded output. It does not establish a lack of format support.

## Results

Measured 3,052 inputs across 88 corpus decoders. 36 formats had at least one comparable result in either workload.

Lower times are better. A dash means no comparable result. † marks libvips cells that include an ImageMagick fallback.

## Photo at 512 × 512 in milliseconds

| Format | PicSetGo | ImageMagick | libvips | Qt |
|---|---:|---:|---:|---:|
| avif | 2.629 | 1.960 | 5.187 | 1.990 |
| bmp | 0.708 | 0.373 | 2.998† | 5.637 |
| dds | 3.338 | — | — | — |
| gif | 1.335 | 2.234 | 1.912 | 1.489 |
| j2k | 103.718 | 27.031 | 26.004 | 24.643 |
| jp2 | 101.214 | 27.269 | 25.863 | 24.812 |
| jpeg | 2.103 | 2.028 | 1.244 | 0.820 |
| openexr | 18.098 | — | — | — |
| png | 4.945 | 2.834 | 4.368 | 2.865 |
| qoi | 0.990 | 1.790 | 3.110† | 0.742 |
| tga | 0.648 | — | 5.080† | 0.202 |
| tiff | 4.040 | 4.216 | 3.341 | 1.863 |
| webp | 5.134 | 2.129 | 6.067 | 2.629 |

## Photo at 1920 × 1080 in milliseconds

| Format | PicSetGo | ImageMagick | libvips | Qt |
|---|---:|---:|---:|---:|
| bmp | 4.392 | 3.079 | 21.739† | 8.813 |
| gif | 8.787 | 16.030 | 11.762 | 11.108 |
| jpeg | 15.714 | 7.795 | 6.871 | 4.376 |
| png | 22.284 | 15.943 | 22.760 | 13.242 |
| qoi | 5.917 | 12.039 | 22.758† | 4.528 |
| tga | 4.361 | — | 37.645† | 1.645 |
| tiff | 13.725 | 19.173 | 11.396 | 7.535 |
| webp | 28.062 | 13.467 | 25.245 | 12.702 |

## Test corpus in microseconds

PicSetGo shows the median for all files in each row. Each peer cell shows **median µs · median speedup of PicSetGo · matched files**. The speedup is the median of peer time divided by PicSetGo time on each matching file. Above 1× favors PicSetGo. Different peers can match different subsets.

| Decoder | Files | PicSetGo | ImageMagick | libvips | Qt |
|---|---:|---:|---:|---:|---:|
| acbm | 12 | 7.35 | — | — | — |
| amigaicon | 71 | 2.32 | 32.40 · 1.82× · 1 | 163.88 · 9.19× · 1 | 74.49 · 4.18× · 1 |
| ani | 10 | 24.52 | — | — | — |
| anim | 45 | 10.38 | — | — | — |
| artstudio | 43 | 51.43 | — | — | — |
| astc | 14 | 2.13 | — | — | — |
| atari8-scr | 8 | 42.65 | — | — | — |
| avif | 14 | 332.60 | 317.62 · 1.10× · 12 | 346.47 · 1.22× · 12 | 76.06 · 0.23× · 14 |
| basis | 2 | 6.22 | — | — | — |
| bclim | 1 | 2.19 | — | — | — |
| bflim | 1 | 10.87 | — | — | — |
| blp | 1 | 3.89 | — | — | — |
| bmp | 77 | 4.89 | 23.91 · 4.79× · 65 | 147.67 · 30.21× · 65† | 61.87 · 12.81× · 60 |
| bntx | 2 | 9.34 | — | — | — |
| bti | 4 | 3.40 | — | — | — |
| cameraraw | 2 | 1,936.96 | — | — | — |
| ctpk | 1 | 3.87 | — | — | — |
| cur | 4 | 7.75 | — | 139.90 · 26.50× · 1† | 61.58 · 11.66× · 1 |
| dcx | 3 | 11.05 | — | 177.10 · 14.86× · 2† | — |
| dds | 183 | 4.61 | 693.80 · 1.87× · 2 | 1,230.51 · 3.32× · 2† | 869.71 · 10.97× · 2 |
| deep | 7 | 4.77 | — | — | — |
| degas | 60 | 87.13 | — | — | — |
| doodle | 31 | 51.42 | — | — | — |
| eps | 7 | 6.90 | — | — | — |
| farbfeld | 7 | 4.05 | 19.40 · 4.83× · 7 | 142.98 · 35.25× · 7† | — |
| fits | 1 | 27.04 | — | — | — |
| gemimg | 3 | 4.45 | — | — | — |
| gif | 21 | 17.56 | 25.07 · 1.65× · 14 | 190.51 · 9.07× · 5 | 12.00 · 0.66× · 5 |
| gim | 27 | 2.69 | — | — | — |
| gnf | 1 | 5.01 | — | — | — |
| gtx | 3 | 5.90 | — | — | — |
| gvr | 13 | 2.12 | — | — | — |
| gxt | 1 | 4.59 | — | — | — |
| heic | 4 | 1,692.45 | 512.91 · 0.31× · 3 | 519.83 · 0.30× · 3 | 256.50 · 0.15× · 3 |
| icns | 14 | 5.32 | — | — | 147.03 · 17.69× · 6 |
| ico | 63 | 8.16 | — | 151.50 · 20.67× · 18† | 71.94 · 8.15× · 25 |
| ilbm | 1328 | 9.94 | — | — | — |
| j2k | 4 | 306.45 | 129.11 · 0.64× · 2 | 257.34 · 1.17× · 4 | 188.15 · 0.90× · 4 |
| jp2 | 4 | 142.24 | 57.92 · 0.39× · 4 | 275.26 · 1.94× · 4 | 175.47 · 1.19× · 4 |
| jpeg | 20 | 41.36 | 36.57 · 0.98× · 20 | 216.69 · 5.83× · 20 | 58.52 · 1.47× · 20 |
| jpegls | 8 | 9.43 | — | — | — |
| jpegxl | 6 | 573.07 | — | 677.78 · 1.44× · 5 | 552.79 · 1.12× · 4 |
| jpegxr | 40 | 246.60 | — | — | — |
| koala | 30 | 61.44 | — | — | — |
| krita | 3 | 33.81 | — | — | — |
| ktx1 | 88 | 3.53 | — | — | — |
| ktx2 | 6 | 11.63 | — | — | — |
| macpaint | 2 | 252.65 | — | — | — |
| mpo | 2 | 11.07 | 37.13 · 3.58× · 2 | 231.65 · 22.20× · 2 | 57.32 · 5.56× · 2 |
| neochrome | 14 | 55.90 | — | — | — |
| netpbm | 40 | 7.53 | 23.61 · 3.24× · 32 | 146.02 · 19.82× · 30† | 66.77 · 9.72× · 26 |
| openexr | 40 | 16.67 | — | — | 67.95 · 4.54× · 9 |
| openraster | 10 | 74.66 | — | — | 203.56 · 2.31× · 2 |
| pbm | 27 | 17.28 | — | — | — |
| pcx | 23 | 7.17 | 28.56 · 3.56× · 9 | 154.73 · 19.91× · 9† | 55.99 · 10.39× · 13 |
| phm | 5 | 4.99 | — | — | — |
| pkm | 12 | 2.25 | — | — | — |
| png | 51 | 11.67 | 35.27 · 2.98× · 51 | 183.54 · 16.80× · 51 | 71.05 · 6.29× · 51 |
| psd | 7 | 5.18 | 26.56 · 5.05× · 6 | 187.02 · 31.28× · 4† | 65.20 · 12.56× · 7 |
| pvr | 82 | 3.00 | — | — | — |
| pxr | 10 | 2.30 | — | — | 46.60 · 20.74× · 4 |
| qoi | 19 | 3.93 | 19.03 · 5.03× · 19 | 139.24 · 35.64× · 19† | 46.42 · 11.76× · 19 |
| radiance | 24 | 6.89 | — | 245.09 · 23.84× · 1 | — |
| rgb8 | 2 | 4.08 | — | — | — |
| rgbn | 1 | 4.42 | — | — | — |
| sct | 3 | 2.31 | — | — | 59.91 · 25.89× · 1 |
| ser | 4 | 3.04 | — | — | — |
| sgi | 8 | 2.23 | 23.18 · 11.03× · 6 | 152.81 · 67.06× · 6† | 55.86 · 24.35× · 7 |
| sixel | 39 | 4.12 | — | — | — |
| softimagepic | 4 | 2.61 | — | — | 36.02 · 13.93× · 1 |
| sunras | 9 | 2.06 | 23.42 · 11.87× · 3 | 149.75 · 75.86× · 3† | 55.36 · 26.07× · 5 |
| tex0 | 3 | 2.04 | — | — | — |
| tga | 36 | 5.87 | — | 144.78 · 23.74× · 24† | 40.87 · 6.87× · 20 |
| tiff | 30 | 8.59 | 38.05 · 4.58× · 26 | 278.94 · 33.99× · 30 | 19.93 · 2.66× · 29 |
| tim | 39 | 4.25 | — | — | — |
| tim2 | 34 | 3.57 | 19.05 · 7.40× · 13 | 144.18 · 48.54× · 2† | — |
| tpl | 2 | 4.28 | — | — | — |
| txtr | 6 | 4.84 | — | — | — |
| vtf | 36 | 3.95 | — | — | — |
| wbmp | 4 | 3.72 | — | — | 8.55 · 2.51× · 4 |
| webp | 8 | 89.65 | 51.65 · 0.44× · 5 | 304.35 · 1.89× · 5 | 63.93 · 0.40× · 5 |
| xbm | 13 | 11.20 | 24.83 · 2.52× · 6 | 147.99 · 15.46× · 6† | 72.11 · 6.77× · 7 |
| xisf | 8 | 19.13 | — | — | — |
| xpm | 27 | 6.33 | 20.97 · 3.50× · 12 | 145.09 · 24.30× · 12† | 69.38 · 11.02× · 24 |
| xtx | 7 | 5.34 | — | — | — |
| xvr | 22 | 2.34 | — | — | — |
| xwd | 10 | 4.81 | — | — | — |
| zxspectrum-scr | 10 | 58.52 | — | — | — |
