# OpenEXR

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: openexr -->

| Operation | Support |
| --- | --- |
| Input | OpenEXR HDR import (`.exr`), using [go-openexr](https://github.com/mrjoshuak/go-openexr) (pure Go), with native HALF/FLOAT samples and an SDR preview |
| Output | OpenEXR (`.exr`) scanline HDR images with 32-bit float samples |
| Image collections | List multipart files with `picsetgo -collection scene.exr`. Use `picsetgo -entry 1 -o part.exr scene.exr` to save the second flat part as a new OpenEXR image. |

## Reading

Import `formats/openexr` or `formats/all` to read `.exr` files, including with
`CGO_ENABLED=0` and WebAssembly. The decoder works entirely in memory, without
filesystem access or temporary files. `formats/stdimage` also registers it
with Go's `image.Decode` and `image.DecodeConfig`. CLI example:

```sh
./picsetgo -o preview.png input.exr
```

Single-part scanline and tiled images support NONE, RLE, ZIPS, ZIP, PIZ, PXR24,
B44/B44A and DWAA/DWAB compression. The highest-resolution tile level is imported.
RGB(A) or luminance Y(A) channels must be HALF or FLOAT; a single named color
layer is accepted when unprefixed channels are absent. Additional channels are
ignored with a warning.

`picsetgo.Decode` accepts only single-part files. For multipart OpenEXR, use
the [Image Collection API](../collections.md) to list parts with `c.Entries()`
and decode a supported flat part with `c.Decode(i)`. Pixel decoding remains
unsupported for deep data, subsampling, YC chroma channels, UINT color channels,
ambiguous color layers and HTJ2K compression.

`decoded.Image.(*openexr.FloatImage)` exposes native linear, premultiplied
`R`, `G`, `B`, `A` float32 planes and `RGBAFloat32At`. HALF values convert exactly;
negative, non-finite and above-one HDR samples are retained. `A == nil` means
opaque; luminance images share their R/G/B slice. Bounds start at `(0,0)`;
original data/display windows and channel/compression details remain in `Meta`.

The standard `image.Image` view and PNG export are **SDR previews**: unpremultiply,
map negative/non-finite colors to zero, apply luminance Reinhard tone mapping,
then the sRGB transfer function. Alpha is clamped to `[0,1]`; non-finite alpha
becomes zero. A warning identifies this conversion. Chromaticities/ICC color
management and exposure controls are not applied; preview primaries assume
linear sRGB/Rec.709. Raw HDR planes remain unchanged.

Input and decoded source-plus-output pixel storage are each limited to 512 MiB;
headers to 1 MiB, channels to 64, and dimensions to 65,536 per axis, subject to
the shared 100-million-pixel limit. Codec scratch memory is additional.

Sources: container parsing follows the [OpenEXR file layout](https://openexr.com/en/latest/OpenEXRFileLayout.html).
The decoder uses the portable compression and HALF conversion packages from
[go-openexr v1.4.40](https://github.com/mrjoshuak/go-openexr/tree/v1.4.40)
(Apache-2.0).

For ZIP, ZIPS and RLE input, the decoder reuses two scratch buffers per
file for prediction and byte reordering. The returned HDR planes own their
samples independently of these buffers.

## Writing

```sh
picsetgo -o output.exr input.png
```

Export writes single-part FLOAT scanlines with lossless ZIP compression.
It keeps decoded OpenEXR RGB(A) or Y(A) sample values and valid data and
display windows. DDS, KTX1, KTX2, PowerVR v3 and VTF export native linear
BC6H samples, including negative values in signed textures and values above one. Swizzled KTX2 alpha is applied to the
RGB channels for OpenEXR. Standard sRGB images are converted to linear RGB
with associated alpha. Native builds use the go-openexr writer. WebAssembly
uses the same ZIP compressor with portable scanline framing.
[LICENSE](../licenses/go-openexr-LICENSE) and
[NOTICE](../licenses/go-openexr-NOTICE) are included, along with the dependency
licenses for [klauspost/compress](../licenses/compress-LICENSE) (BSD-3-Clause
and bundled notices) and [go-jpeg2000](../licenses/go-jpeg2000-LICENSE)
(Apache-2.0). Fixture provenance is in [testimgs/openexr](../../testimgs/openexr/README.md).

## Metadata

OpenEXR defaults to the first image part. Register `openexr.Adapter{Part: 1}`
to select the second part. The result reports the data-window dimensions,
the part type, the selected `PageIndex` and the total `PageCount`.
`Document` gives the display-window dimensions and available print resolution
in pixels per inch. `Document.PageNames` lists names in part order, with an
empty string for an unnamed part.

`Previews` lists the selected part's embedded `preview` attributes and the
lower mipmap and ripmap levels declared by tiled headers. An embedded preview
sets `Document.HasThumbnail`. Its byte range covers the RGBA8 samples.
Malformed previews remain in `Native` with a warning. Pixel validity stays
unknown because inspection reads only the headers.

Each `Native` block contains the complete serialized header attribute,
including its name, type, length and payload. Read stops at the end of the headers,
which have a combined 16 MiB limit. Set `metadata.Comments` or `openexr.Owner`
to an empty string for a present empty value, or use `Remove` to delete the
attribute. Edits validate the chunk offset tables and chunk headers.
[OpenEXR file layout](https://openexr.com/en/latest/OpenEXRFileLayout.html)
[OpenEXR standard attributes](https://openexr.com/en/latest/StandardAttributes.html)

See the [metadata adapter reference](../metadata/adapters.md) for field support and editing restrictions.
