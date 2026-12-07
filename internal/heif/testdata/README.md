# HEIC and AVIF fixtures

These original synthetic images were generated for picsetgo. All are 3x2
pixels. Each row of `opaque.png` is RGB `(80,120,160)` with alpha 255.
`alpha.png` has the same RGB, with alpha values `[255,128,0]` across each row.
`premultiplied.png` contains RGB `[(80,120,160),(40,60,80),(0,0,0)]` and the
same alpha values. This corresponds to straight RGB `(79,119,159)` at alpha
128 after integer unpremultiplication, and transparent black at alpha zero.

The binary fixtures were encoded with libheif 1.23.4, x265 and AOM in lossless
mode, 4:4:4 RGB (identity matrix), BT.709 primaries and sRGB transfer. The odd
width exercises native row padding; HEVC also exercises encoded-size cropping.
The rotated fixtures store a clockwise 90-degree container rotation, producing
a 2x3 image with alpha `[255,128,0]` down each column.

Regenerate with `heif-enc` and the HEVC/AVIF encoder plugins installed:

```sh
for format in heic avif; do
    heif-enc -L --colour_primaries 1 --transfer_characteristic 13 --no-alpha -o opaque.$format opaque.png
    heif-enc -L --colour_primaries 1 --transfer_characteristic 13 -o alpha.$format alpha.png
    heif-enc -L --colour_primaries 1 --transfer_characteristic 13 --rotate-cw 90 -o rotated.$format alpha.png
    heif-enc -L --colour_primaries 1 --transfer_characteristic 13 --premultiplied-alpha -o premultiplied.$format premultiplied.png
done
```

The output suffix selects HEVC or AV1. Regenerated binaries can differ between
encoder versions; rerun the native pixel tests after regeneration.

`compressed512.avif` is an authored 512x512 solid-image regression input
(345 bytes), retained from the caller-limit work. It proves that a small encoded
file may need a large raster, and that metadata parsing need not reserve it.
It is not a browser pixel oracle. SHA256:
1557bd0c7834419adf880d80a3c9a6557de552a1227d5103d74db8caaa0baaa0
