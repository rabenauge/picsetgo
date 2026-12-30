# Performance follow-up for 0.6.4, 2026-12-30

[All 88 decoders and peer timings](2026-12-30-decoder-current.md) ·
[Go allocations and process peaks](2026-12-30-decoder-peak.md) ·
[Earlier preview work](2026-12-30-decoder-optimizations.md)

The local baseline was `bb8edbe`. Linux amd64, Ryzen 7 7730U, Go 1.27.5.
Unless noted, these paired tests used default Go build tags, logical CPU 3,
one Go processor and five passes per build with alternating order.
Times and Go heap bytes per operation are medians. A few percent of timing
variation can come from machine load. Archive comparisons with older
revisions ran separately and should be read alongside these paired results.

## OpenEXR

Reusing ZIP, ZIPS and RLE scratch buffers across chunks reduced allocations
for the 512 × 512 ZIP photo from 12,591,824 B to 4,465,360 B per decode
(48.03 to 17.03 B/pixel). Its separate cold Linux process reached
25,080 KiB of resident memory including the runtime. On the 570 × 375
`openexr-photo` benchmark the paired median fell from 21.75 to 13.14 ms
and from 10,367,183 to 3,749,014 B per decode.

## JPEG 2000

The default build keeps `go-jpeg2000 v1.5.12`. PicSetGo avoids a repeated
header parse for full decodes with limits. It restores sub-byte scaling and
removes premultiplication in place on eligible integer rasters. Full pixel
hashes agreed across the two builds.

| 512 × 512 input | Before ms | After ms | Before B/op | After B/op |
|---|---:|---:|---:|---:|
| JP2, 8-bit associated RGBA | 247.13 | 234.26 | 36,997,160 | 24,392,909 |
| J2K, 4-bit RGBA | 125.23 | 115.57 | 36,340,896 | 23,748,128 |

Both files used a lossless gradient with alpha equal to the low byte of
x + y and channels equal to alpha divided by 2, 3 and 7 with integer
rounding. The JP2 header marked opacity as associated. Each pass warmed
up once and measured at least three in-memory calls to `DecodeWithLimits`
over at least 400 ms.

The largest 8-bit RGB inputs still spend much of their time in the codec's
entropy decoder. A separate [profile-guided build](../testing.md#large-images-and-encoders)
trained on the 4K JP2 reduced allocations on the corresponding raw J2K
from 593.92 to 488.63 MB per call. Three pairs of single decodes gave
median times of 3.98 and 3.53 seconds. All 12 large-image pixel hashes
matched. The two formats used the same scene. The result is specific
to this profile and does not apply to ordinary library builds.

## Encoding

The [Go benchmarks](../testing.md#benchmarks) used 250 ms per case and
the same input generators in both builds. Allocation counts include
buffering the encoded output. The new RGBA case uses premultiplied
samples. The WebP fast row compares two options in the current build.

| Case | Before ms | After ms | Before B/op | After B/op | Encoded bytes before → after |
|---|---:|---:|---:|---:|---:|
| JPEG, associated alpha, 1920 × 1080 | 104.50 | 42.48 | 16,974,352 | 262,640 | 78,796 → 78,796 |
| PNG, photo | 20.53 | 18.23 | 1,735,344 | 1,730,401 | 300,325 → 300,325 |
| PNG, alpha, 1920 × 1080 | 69.22 | 70.25 | 1,201,488 | 1,184,000 | 38,190 → 38,190 |
| PNG, opaque 16-bit | 16.28 | 15.05 | 1,416,111 | 1,409,376 | 127,057 → 127,057 |
| PNG, alpha 16-bit | 21.78 | 22.26 | 1,743,080 | 1,741,920 | 185,290 → 185,290 |
| GIF, photo | 11.07 | 8.52 | 575,752 | 575,753 | 71,401 → 71,401 |
| GIF, moving square | 4.24 | 3.85 | 467,240 | 467,240 | 628 → 628 |
| WebP, default lossless | 988.46 | 1,053.70 | 54,275,376 | 54,275,376 | 281,274 → 281,274 |
| WebP, default → fast lossless | 1,053.70 | 18.41 | 54,275,376 | 2,186,502 | 281,274 → 581,778 |

JPEG compositing avoids allocating interface values for every RGBA pixel.
PNG and APNG reuse row storage and chunk headers. The alpha PNG cases
used fewer allocations with little change in timing. GIF skips reading
unselected colors during opaque photo sampling. In `TestGIFCropLocalPalette`
a two-pixel change on a 20 × 20 indexed canvas needed only four local
palette slots instead of 256. Trimming the unused suffix reduced the
two-frame GIF from 1,650 to 891 bytes, preserving both changed colors.
The default WebP search
was unchanged. The optional [fast search](../formats/webp.md#writing)
preserves straight RGBA but more than doubled the output size on this
photo. Measure both speed and file size on representative images.
