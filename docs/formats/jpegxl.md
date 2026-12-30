# JPEG XL

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: jpegxl -->

| Operation | Support |
| --- | --- |
| Input | JPEG XL still image import (`.jxl`), including lossless and lossy coding, alpha and 16-bit output |

PicSetGo can decode JPEG XL and [edit metadata](#metadata) in existing files.
Encoding new JPEG XL images remains under evaluation. See
[reference round trips and encoder options](../verification/2026-12-30-export-codecs.md#jpeg-xl).

## CLI example

```sh
picsetgo -metadata photo.jxl
picsetgo -o preview.png photo.jxl
```

## Reading

Import `formats/jpegxl` or `formats/all` to decode `.jxl` files through
PicSetGo. Import `formats/stdimage` to use `image.Decode` and
`image.DecodeConfig` under the name `jpegxl`. Both the raw codestream and the
JPEG XL box container are recognized by signature. The decoder uses the
Pure Go portions of gojxl v0.2.0 and works with `CGO_ENABLED=0`.
[Source and licenses](../../internal/gojxl/README.md)

The decoder returns the first displayed frame, including for animated
inputs. It handles Modular and VarDCT, 8- and 16-bit output, straight and
premultiplied alpha, and the codestream's orientation. Rotated grayscale
retains its grayscale image type. When source color conversion is supported,
unassociated integer samples are rendered to sRGB. Associated samples retain
their decoded color space. If the result needs an ICC profile, the metadata
reports the profile size and the decoder adds a warning. Floating-point
samples are clipped to the normalized range and quantized to 16 bits.

`DecodeConfig` reads the codestream header to return oriented dimensions and
the output color model. The decoder uses the shared 512 MiB input limit and
100-million-pixel limit. Per-image and per-frame checks also budget major
work buffers and limit the number of frames processed to find the first
displayed one. The decoder bounds the header probe to 1 MiB of codestream
data. [JPEG XL testing](../testing.md#jpeg-xl)

## Metadata

JPEG XL inspection reads the original ICC profile from the codestream before
frame decoding. It prefers XMP to EXIF for descriptive fields and edits
existing copies of each changed field. Rewrites preserve the stored codestream,
its fragmentation and other container boxes. Brotli-compressed EXIF, XML and
JUMBF are exposed as decompressed payloads in `Native`. Changed packets are
written as ordinary boxes. Edits that could affect opaque XML metadata or
JPEG bitstream reconstruction return an error. The combined metadata limit is
16 MiB. [JPEG XL file format](https://www.iso.org/standard/91379.html) ·
[Go Brotli decoder](https://github.com/andybalholm/brotli) ·
[Brotli license](../../internal/gojxl/LICENSE.brotli)

See the [metadata adapter reference](../metadata/adapters.md) for field support and editing restrictions.
