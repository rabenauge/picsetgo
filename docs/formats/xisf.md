# PixInsight XISF

[Documentation](../README.md) · [Format support](README.md) · [Collections](../collections.md)

<!-- formats: xisf -->

PicSetGo reads monolithic XISF 1.0 files with the signature `XISF0100`.
Use the key `xisf`. Each top-level `Image` is a collection `part` with
its own geometry, optional ID, properties and FITS keyword list.
The first image is selected by default.

```sh
picsetgo -collection stack.xisf
picsetgo -entry 0 -metadata-json stack.xisf
picsetgo -entry 0 -metadata-policy preserve -o stack.fits stack.xisf
```

In Go, import `github.com/rabenauge/picsetgo/formats/xisf` and use
`xisf.DecodeImage(r, index)`. Indices start at zero.
`img.Image.(*xisf.Image).Pix` contains the decompressed bytes in the
declared layout. `PhysicalAt(x, y, channel)` returns a finite sample as
`float64`. Use `RawSampleAt` for the exact unsigned value or IEEE bit pattern.

## Supported images

| Feature | Input |
| --- | --- |
| Samples | UInt8, UInt16, UInt32, UInt64, Float32, Float64 |
| Color | Gray or RGB, optionally with one straight alpha channel |
| Storage | Planar or Normal (interleaved), little- or big-endian |
| Blocks | Attached, inline or embedded. Text data may use Base64 or hex |
| Compression | zlib, LZ4, LZ4HC, Zstandard, byte shuffle and subblocks |
| Data integrity | SHA-1, SHA-256 and SHA-512 when declared on the pixel block |

The image view maps unsigned samples over their full range and floats over
the declared `bounds` (default 0 to 1). The 16-bit preview clamps values
outside these bounds. Nonfinite samples display as zero. Automatic
[FITS export](fits.md#export) retains native sample precision and drops
alpha. External resources, complex samples, additional alpha channels,
color-space transformations and XISF writing are unsupported. The XML
header is limited to 16 MiB.

## Metadata

`Metadata.XISF` in Go and `xisf` in JSON describe the selected image.
`properties` and `fileProperties` contain simple XML properties.
`keywords` keeps repeated FITS keyword values in order. The metadata
reader retains the original XML in `Native`, which can include inline
pixel data. It does not retrieve external property data.

The reader maps object name, observer, camera name and exposure time
to shared fields. Native image properties take precedence over the
corresponding FITS keywords. FITS comments are also available. The
adapter is read-only.

See the [XISF specification](https://pixinsight.com/doc/docs/XISF-1.0-spec/XISF-1.0-spec.html)
and the [Python XISF reader](https://pypi.org/project/xisf/) for format
background. Compression support uses [pierrec/lz4](../licenses/lz4-LICENSE)
and [klauspost/compress](../licenses/compress-LICENSE).
