# JPEG

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: jpeg -->

| Operation | Support |
| --- | --- |
| Input | JPEG photographs (`.jpg`, `.jpeg`), including baseline and progressive 8-bit images in grayscale or color and [Ultra HDR](#ultra-hdr) images. |
| Output | JPEG (`.jpg`, `.jpeg`) with adjustable quality |
| Image collections | The primary photograph comes first, followed by readable JPEG thumbnails from EXIF and the Ultra HDR gain map when present. See [entry selection](../collections.md). |

For indexed stereo pairs and multi-angle photographs, see [MPO](mpo.md).

For common 4:2:0 JPEGs of at least 65,536 pixels, PicSetGo decodes
baseline images with one interleaved scan directly into padded Go YCbCr
planes. For the ten-scan progressive layout commonly used by libjpeg,
it keeps 16-bit coefficients and tracks nonzero frequencies per block.
Both layouts read entropy data in blocks and use a single lookup for
short AC codes and their signed values in the first coefficient pass.
The [inverse transform](../../internal/jpeg420/idct.go) uses the Go 1.27
fixed-point arithmetic ([license](../../internal/jpeg420/LICENSE)).
Other scan sequences, restart intervals, other sampling layouts and
unsupported marker or table combinations go through `image/jpeg`.
Both paths check the same raster and plane budgets. Progressive decoding
advances the ten scans together and reuses a single row of MCU coefficients.

For [bounded previews](../previews.md), the pure-Go 4:2:0 readers reconstruct
4 × 4, 2 × 2 or 1 × 1 samples per 8 × 8 block when the target fits.
They round partial edge blocks up before fitting the original aspect ratio.
The low-pass transform can change preview pixels. Full-size and Ultra HDR
decodes retain the complete inverse transform.

JPEG export composites transparency over white. For partially transparent
`*image.RGBA` input it adds the white background directly to premultiplied
samples without allocating a color object per pixel. For `*image.NRGBA` input,
the encoder reads opaque pixels directly and composites partially transparent
images as it reads them, without allocating a second full-size raster.

## Ultra HDR

[Ultra HDR JPEG](https://developer.android.com/media/platform/hdr-image-format)
stores a base photograph and a second JPEG called a gain map. The map describes
how much to brighten or darken each part of the photograph. PicSetGo uses the
existing `jpeg` format key and reports `Variant` as `Ultra HDR`.

```sh
picsetgo -metadata photo.jpg
picsetgo -collection photo.jpg
picsetgo -o photo.hdr photo.jpg
```

To extract the map, find the index of the `gainMap` entry in the collection.
For example, use `picsetgo -entry 1 -o gain.png photo.jpg` when the index is 1.

In Go, the decoded `img.Image` is a `*jpeg.UltraHDRImage` from `formats/jpeg`.
Its `At` method displays the base image. `GainMap` holds the grayscale or RGB
image at its stored resolution. `RGBAFloat32At` returns linear RGB relative
to SDR white at full HDR headroom. It samples smaller maps bilinearly before
applying inverse gamma and the per-channel gain. If the base is already HDR,
the linear view uses that rendition directly. The calculation assumes the
sRGB transfer curve and matching primaries. It performs no ICC conversion.
HDR encoders such as Radiance use `PremultipliedRGBAFloat32At`.

`Metadata.HDR.GainMap` (JSON `hdr.gainMap`) includes the map's byte offset,
length, dimensions, channel count, gain limits, gamma, offsets and display
capacities. The reader checks the XMP container directory or MPF index and
prefers valid ISO 21496-1 parameters over XMP when both are present. The
auxiliary XMP and ISO packets appear in `Native` with `Source` set to `GainMap`.
A missing or damaged map can leave the base image usable with a warning.
Decode limits apply to both rasters.

The JPEG metadata adapter edits the base photograph and its ICC profile.
It copies the auxiliary JPEG byte for byte and updates MPF sizes and offsets.
Privacy cleanup checks both images. If cleanup changes the auxiliary JPEG's
size, the adapter updates the XMP directory and MPF index where present.
Full stripping retains the rendering parameters and rebuilds gain map XMP
without unrelated properties. Both compressed scans remain unchanged.

The writer requires an unambiguous pair with consistent declarations. It
rejects extended XMP, damaged gain maps, conflicting indexes and unsupported
additional items. Privacy cleanup requires zero-filled padding between the
images and no trailing data. The JPEG encoder still exports only the base
rendition.

## Writing

```sh
picsetgo -jpeg-quality 90 -o photo.jpg source.png
```

JPEG writes 8-bit output using Go's JPEG encoder. The default quality is 75.
Choose a value from 1 to 100 with `-jpeg-quality`, or pass
`*image/jpeg.Options` as `EncodeOptions.FormatOptions` in Go.
JPEG composites transparency over white.

## Metadata and previews

See [shared XMP, EXIF and IPTC fields](../metadata/adapters.md#shared-xmp-exif-and-iptc-fields) and [EXIF display orientation](../previews.md#exif-display-orientation).

See the [metadata adapter reference](../metadata/adapters.md) for field support and editing restrictions.
