# JPEG

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: jpeg -->

| Operation | Support |
| --- | --- |
| Input | JPEG photographs (`.jpg`, `.jpeg`), including baseline and progressive 8-bit images in grayscale or color. |
| Output | JPEG (`.jpg`, `.jpeg`) with adjustable quality |
| Image collections | The primary photograph comes first, followed by readable JPEG thumbnails from EXIF. See [entry selection](../collections.md). |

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
