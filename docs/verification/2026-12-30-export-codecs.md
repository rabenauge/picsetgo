# AVIF and JPEG XL export checks for 0.6.4

[Development](../development/README.md) · [AVIF](../formats/avif.md) · [JPEG XL](../formats/jpegxl.md)

Run `go run ./scripts/check-export-codecs.go` from the repository root.
The [probe](../../scripts/check-export-codecs.go) generates a 65 × 47
straight RGBA gradient with transparent and partially transparent columns.
It writes AVIF with the built-in adapter, pipes PNG to FFmpeg 7.1.6
with `-c:v libjxl -distance 0` for the JPEG XL reference, then reads
each output through PicSetGo. FFmpeg is only needed for this check.

All 3,055 pixels were compared in each case. RGB and alpha counts can
overlap. Maximum absolute differences use the 0–65,535 channel scale.

| Encoder | Input → decoded bits | Bytes | Changed RGB | Changed alpha | Max RGB | Max alpha |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| AVIF default | 8 → 8 | 587 | 3,000 | 799 | 2,313 | 257 |
| AVIF lowest quantizer | 8 → 8 | 2,625 | 1,976 | 0 | 771 | 0 |
| libjxl | 8 → 8 | 164 | 0 | 0 | 0 | 0 |
| AVIF default | 16 → 8 | 587 | 3,055 | 2,961 | 2,339 | 504 |
| AVIF lowest quantizer | 16 → 8 | 2,625 | 3,054 | 2,961 | 813 | 252 |
| libjxl | 16 → 16 | 473 | 0 | 0 | 0 | 0 |

## AVIF

Keep the existing pure Go still encoder. For `*image.NRGBA64`, taking
the high byte of each straight channel before conversion reduced the
maximum RGB error at the lowest quantizer from 52,789 to 813 on this
fixture. The regression test compares encoded low-alpha samples with
their 8-bit equivalents. Color conversion and 4:2:0 sampling can still
change RGB. Use PNG for exact 16-bit RGBA. A future encoder upgrade
should test 4:4:4 and high bit depths separately.

## JPEG XL

PicSetGo 0.6.4 supports [metadata edits](../formats/jpegxl.md#metadata)
on existing JPEG XL files. Encoding new JPEG XL images remains under
evaluation. The two
[libjxl](https://github.com/libjxl/libjxl) outputs verify the existing
decoder on these gradients. Sizes on synthetic gradients say little
about compression of photographs.

The [pure Go jxl encoder](https://github.com/gen2brain/jxl#encoding)
assumes sRGB and discards alpha. The
[jpegxl wrapper](https://github.com/gen2brain/jpegxl) uses libjxl
through a shared library or a WebAssembly runtime. Before adding a
dependency, verify standalone Go and browser builds, bundle size, peak
memory, lossless 8/16-bit RGBA including hidden RGB, ICC and metadata
handling, and interoperability in both directions. Neither candidate
is linked into PicSetGo by this check.
