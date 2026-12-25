# Pixar Raster

[Documentation](../README.md) · [Format support](README.md) · [Reading metadata](../metadata/reading.md)

<!-- formats: pxr -->

PicSetGo imports Pixar Raster (`.pxr`) under the key `pxr`. Detection uses
the four signature bytes `80 E8 00 00`. This also identifies older Pixar
pictures with a `.pic` suffix alongside [Softimage PIC](softimage.md)
and [Radiance HDR](radiance.md).

```sh
picsetgo -info render.pxr
picsetgo -metadata-json render.pxr
picsetgo -metadata-policy preserve -o render.png render.pxr
```

## Pixels

The decoder reads interleaved tiles and scanline packets, including
literal pixels, runs and shared alpha. It follows the tile directory,
clips edge tiles to the image and fills empty tiles with zero samples.
For a raw image with no tile dimensions or directory entry it also
accepts a single raster starting at byte 1024.

- A single channel is displayed as grayscale. For multiple channels,
  missing colors are zero and missing alpha is opaque. The decoder uses
  the file's alpha convention. Mode 0 means premultiplied and mode 1
  means straight alpha.
- Eight-bit pictures produce Go Gray, RGBA or NRGBA images.
- Twelve-bit fixed-point pictures use little-endian words. Go's
  `*pxr.Image12` keeps the original 12-bit codes in `Pix` in row order,
  with one grayscale or four RGBA values per pixel. The 16-bit display
  maps 0 to black and 2048 to white. Values above white saturate and
  negative codes (3072–4095) display as zero. PNG conversion uses this
  display range.

## Go and metadata

Import `github.com/rabenauge/picsetgo/formats/pxr` or `formats/all`.
Use `pxr.Decode(r)` to read the picture or `pxr.DecodeConfig(r)` to read
the first 512 bytes. Importing `formats/stdimage` also registers PXR with
Go's `image.Decode` and `image.DecodeConfig`.

The decoded image exposes `img.Meta["pxr"].(pxr.Header)`. The read-only
metadata adapter reports the same header in `Metadata.PXR` and JSON
`pxr`, including version, tile dimensions, channel mask, storage, block
size, alpha mode and canvas offsets. It maps the inline label to
`description` and retains the original 512 bytes in `Native`. It does
not follow label continuation pointers or translate pixels by the canvas
offset. PXR export and in-place editing are unavailable.

The decoder follows the stored picture specification in the
[Pixar Image Computer User's Manual](https://bitsavers.org/pdf/pixar/Pixar_Image_Computer_Users_Manual_v1.2_Dec1986.pdf#page=194).
The standard 8-bit RGB layout was checked against
[Pillow's Pixar reader](https://pillow.readthedocs.io/en/latest/_modules/PIL/PixarImagePlugin.html)
using its [reference file](https://github.com/python-pillow/Pillow/blob/main/Tests/images/hopper.pxr).
Tests for the other layouts use constructed examples.
