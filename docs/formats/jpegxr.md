# JPEG XR

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: jpegxr -->

| Operation | Support |
| --- | --- |
| Input | JPEG XR / HD Photo import (`.jxr`, `.wdp`, `.hdp`) with native integer and HDR samples |
| Image collections | Select an individual page by its zero-based directory index. See [entry selection](../collections.md). |

## CLI example

```sh
picsetgo -collection scan.jxr
picsetgo -entry 0 -o first.png scan.jxr
```

## Reading

Import `formats/jpegxr` or `formats/all` to decode the first image in a
JPEG XR, HD Photo or Windows Media Photo file. PicSetGo detects the Annex A
container signature for `.jxr`, `.wdp` and `.hdp`. Import `formats/stdimage`
to use the format name `jpegxr` with Go's `image.Decode` and
`image.DecodeConfig`. The decoder is Pure Go and is available with
`CGO_ENABLED=0` on Linux, FreeBSD, macOS and Windows.

| Source samples | Decoded image |
| --- | --- |
| 1-bit or 8-bit grayscale | `*image.Gray` |
| 16-bit unsigned grayscale | `*image.Gray16` |
| 8-bit RGB/BGR, RGBX or straight RGBA/BGRA | `*image.NRGBA` |
| 16-bit unsigned RGB or straight RGBA | `*image.NRGBA64` |
| Premultiplied 8-bit or 16-bit RGBA/BGRA | `*image.RGBA` or `*image.RGBA64` |
| 8-bit CMYK | `*image.CMYK` |
| HALF or FLOAT grayscale, RGB and RGBA | `*jpegxr.FloatImage` |

Supported modes include lossless and lossy coding, spatial and frequency
packet layouts, overlap modes 0–2, soft and hard tiles, YUV 4:4:4, 4:2:2
and 4:2:0, embedded and separate alpha, whole-frame and local quantizers,
and omitted or trimmed subbands. The selected directory determines presentation
orientation. The default decoder uses the first directory. The header-only configuration path reads the IFD and pixel
GUID. On forward-only readers, backward metadata offsets must point into
the first MiB. The format-specific `DecodeConfig` can also use a seekable
reader. Decode validates the declared ranges against the file size and
exposes dimensions, source depth, alpha, orientation, tile grid, layout
and band presence in `Meta`. Associated integer RGB samples are capped at
their alpha to satisfy the Go RGBA model when lossy reconstruction overshoots.

`decoded.Image.(*jpegxr.FloatImage)` exposes native `Pix` samples,
`NativeRGBAFloat32At` and the alpha association. HALF expands exactly to
float32 and FLOAT retains the precision coded in the file.
`RGBAFloat32At` returns premultiplied samples for consumers using the
same structural interface as OpenEXR. The `image.Image` view and PNG
export produce a 16-bit Reinhard-tonemapped SDR preview. The preview
assumes linear sRGB/Rec.709 primaries and ignores embedded color profiles.

Bare codestreams,
ISO box-based or motion JPEG XR, tile stretching, packed RGB 555/565/101010,
RGBE, signed/fixed-point samples, CMYK at other depths, CMYK with alpha,
standalone YCC output and general N-component pixel formats remain
unsupported. Separate alpha uses the single-plane form emitted by jxrlib
and the T.835 reference encoder. JPEG XR export is outside the decoder's
scope. The shared 100-million-pixel and 512 MiB input limits apply. A 512 MiB
budget combines the encoded file, output rasters and major work buffers.
The decoder allows up to 262,144 tile packets and uses full-frame
coefficient planes at native channel resolution.

The container and codec follow [ITU-T T.832](https://www.itu.int/rec/T-REC-T.832-201906-I/en).
Tables and algorithms adapted from the Microsoft reference implementation
retain its copyright and BSD-2-Clause terms. [jxrlib](https://github.com/mircomir/jxrlib),
[license](../../formats/jpegxr/LICENSE.jxrlib).

See [JPEG XR testing](../testing.md#jpeg-xr) for exact reference comparisons,
fuzz targets and benchmarks.

## Metadata

JPEG XR reads prefer XMP when both sources supply a field, and edits
update existing copies of the changed field. EXIF and GPS directory blocks
and their referenced values retain the original file offsets in `Native`.
Rewrites append updated image directories. The stored image and alpha
codestreams retain their original bytes and positions, and opaque data stays
in place. Repeated edits can increase file size. Old metadata can still be
recovered from the output, so use a separate redaction process for privacy
removal. JPEG XR inspection limits native metadata to 16 MiB per image.
[JPEG XR tag-based file format](https://www.itu.int/rec/T-REC-T.832)

See the [metadata adapter reference](../metadata/adapters.md) for field support and editing restrictions.
