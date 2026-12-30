# AVIF

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: avif -->

| Operation | Support |
| --- | --- |
| Input | AVIF primary still image with 8-, 10- or 12-bit samples |
| Output | AVIF still images (`.avif`) using the pure Go gav1d encoder |

## Reading

AVIF decoding works in the default build, including `CGO_ENABLED=0`, through
[gav1d](https://github.com/gen2brain/gav1d) v0.4.1, a pure-Go port of
[dav1d](https://code.videolan.org/videolan/dav1d). Import `formats/all` or
`formats/avif` as usual. No native library or build tag is required:

```bash
go build -o picsetgo ./cmd/picsetgo
./picsetgo -o output.png input.avif
```

PicSetGo decodes the primary still image, preserves alpha and 8/10/12-bit
precision, and applies container crop, rotation and mirroring. Metadata reports
the final dimensions. Allocation checks reserve eight bytes per pixel for
high-bit-depth output, limiting AVIF to 67,108,864 pixels (512 MiB of RGBA16).
The same pixel limit applies to coded frames and assembled grids. Animation,
HDR rendering and application-level ICC color management are unavailable in
the pixel decoder. Use the [metadata adapter](heic.md#metadata) for EXIF and XMP.

Importing gav1d also registers AVIF major-brand signatures with Go's `image`
package. Use PicSetGo's API or `formats/avif.Decode` for PicSetGo metadata,
limits, automatic transforms and premultiplied-alpha correction; direct
`image.Decode` uses gav1d's defaults.
For full images, `DecodeWithLimits` uses the AVIF decoder's own dimension
and byte checks to avoid a duplicate header pass.
For per-call limits and metadata queries, see
[Primary-image metadata and caller decode limits](heic.md#primary-image-metadata-and-caller-decode-limits).

Source and license: gav1d is BSD-2-Clause; its
[COPYING](https://github.com/gen2brain/gav1d/blob/v0.4.1/COPYING) credits VideoLAN,
the dav1d authors and the Alliance for Open Media (the encoder uses a port of
libaom's forward transform). A copy is included in
[docs/licenses/gav1d-COPYING](../licenses/gav1d-COPYING) for redistribution.
See also the upstream [AV1 patent license](https://github.com/gen2brain/gav1d/blob/v0.4.1/PATENTS).

## Writing

Import `formats/avif` or `formats/all` to register the gav1d encoder alongside
its decoder. Both work without CGO or native libraries. The CLI selects AVIF
from the output suffix or an explicit format:

```sh
go run ./cmd/picsetgo -o output.avif input.iff
go run ./cmd/picsetgo -format avif input.iff
```

The shared Go API accepts `*avif.EncodeOptions`:

```go
import "github.com/rabenauge/picsetgo/formats/avif"

// img is a *picsetgo.Image, including a newly created canvas.
data, err := picsetgo.EncodeBytes(img, "avif", &picsetgo.EncodeOptions{
    FormatOptions: &avif.EncodeOptions{
        Quality:      75,
        QualityAlpha: 100,
        Speed:        6,
    },
})
```

Nil options (including a typed nil pointer) use quality 60 and speed 6.
`Quality` and `QualityAlpha` accept 1–100; zero selects the default quality or,
for alpha, follows color quality. `Speed` accepts 0–10 (slowest to fastest),
with -1 selecting 6. An explicit zero-valued options struct uses speed 0.
`Threads` is nonnegative; zero uses `GOMAXPROCS`. Invalid types or values return
`ErrInvalidEncodeOptions` before writing output. The CLI uses defaults; custom
codec settings are available through the Go API.

Output is an 8-bit still image with partial-alpha support, using grayscale for
`*image.Gray` and YCbCr 4:2:0 for color. Higher-precision sources are reduced to
8 bits. For `*image.NRGBA64`, the high byte of each straight channel
is retained before color conversion, even at zero alpha. See the
[8-bit and 16-bit round trips](../verification/2026-12-30-export-codecs.md).
`Lossless: true` selects the lowest quantizer for color and alpha, but
RGB conversion and chroma subsampling still apply; it does not promise an exact
RGB roundtrip. Use PNG when exact RGB or 16-bit output is required. Source
metadata is not embedded. The common animation modes apply: `auto`/`first`
export the primary image, while `all` rejects animated sources.

Encoding rejects dimensions above 65,536 pixels per axis or the conservative
67,108,864-pixel allocation limit before pixel conversion. Writers remain open,
and errors (including short writes) propagate through `*picsetgo.EncodeError`.
Source and license details are in [AVIF decoding](#reading).

See [AVIF and HEIC limits](heic.md#primary-image-metadata-and-caller-decode-limits) and [HEIF metadata](heic.md#metadata).

See the [metadata adapter reference](../metadata/adapters.md) for field support and editing restrictions.
