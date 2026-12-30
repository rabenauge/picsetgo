# Windows bitmaps

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: bmp -->

| Operation | Support |
| --- | --- |
| Input | BMP decoder for indexed/direct-color Windows bitmaps, bitfields, and RLE4/RLE8 (.bmp) |
| Output | BMP (`.bmp`) uncompressed Windows bitmaps |

## Writing

```sh
picsetgo -o picture.bmp source.png
```

BMP composites transparency over white.
BMP writes uncompressed Windows bitmaps.

## DIB headers and limitations

Supported (covered by pixel-level tests):

- `BITMAPINFOHEADER` (40 bytes), the 52/56-byte mask extensions, and
  `BITMAPV4HEADER` / `BITMAPV5HEADER` (108/124 bytes).
- `BITMAPCOREHEADER` (12 bytes) with 1-, 4-, 8-, or 24-bit pixels and
  three-byte palette entries, including BMP files smaller than 54 bytes.
- Uncompressed 1-, 4-, and 8-bit indexed color, 16-bit RGB555, 24-bit BGR,
  and 32-bit BGRX. The unused byte of a normal 32-bit `BI_RGB` BMP is ignored;
  its pixels are opaque.
- `BI_BITFIELDS` at 16/32 bits, including RGB555, RGB565, and generic
  contiguous, non-overlapping RGB masks. Channel values are scaled to 0–255.
- `BI_ALPHABITFIELDS` at 16/32 bits with a required alpha mask. RGB masks
  follow a 40-byte header or occupy the extended header's mask fields;
  alpha follows a 40-byte `BI_ALPHABITFIELDS` header or resides in a
  56/108/124-byte header. An explicit alpha mask in those larger headers is
  also honored for `BI_BITFIELDS`. Absent alpha means opaque pixels.
- Bottom-up and top-down uncompressed/bitfield BMPs, with DWORD row padding.
- Bottom-up RLE4/RLE8: encoded and absolute runs, EOL, EOB, delta, and word
  padding. Skipped pixels use palette index 0. A nonzero `biSizeImage` bounds
  the compressed stream; if zero, the BMP stream must still end with EOB.
- Explicit pixel offsets, including gaps before pixel data. Malformed masks,
  palette indices, offsets, dimensions, truncated data and out-of-bounds RLE
  commands are rejected with errors.

Not supported:

- DIB payloads compressed as JPEG or PNG; OS/2 2.x headers and compression
  extensions; header sizes other than 12, 40, 52, 56, 108, and 124 bytes.
- Color management using V4/V5 color-space, gamma or ICC profile metadata;
  color channels are decoded without applying these transforms.
- Top-down RLE images (invalid for these DIB compression modes).

## Metadata

The read-only `metadata/bmp` adapter reports the DIB header variant, stored
bits per pixel, channel mask depths, palette size, alpha and compression.
Positive horizontal and vertical densities populate `pixelsPerMeter` and
`Technical.DPI`. Header inspection stops before the raster unless it needs
to reach a later profile.

V4 and V5 headers can declare sRGB or calibrated RGB endpoints and gamma.
A common gamma is reported when all three channel declarations agree.
The original file and DIB headers remain available in `Native`. V5 embedded
ICC profiles are limited to 16 MiB. Linked profile references remain raw
bytes and the adapter never opens an external file. An RLE stream needs a
declared image size to distinguish a following profile from image data.
