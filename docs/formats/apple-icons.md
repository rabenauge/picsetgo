# Apple icons

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: icns -->

| Operation | Support |
| --- | --- |
| Input | Apple Icon Image (`.icns`) |
| Output | Apple Icon Image (`.icns`) with standard and Retina sizes and transparency |
| Image collections | Each icon entry represents an available size and encoding. See [entry selection](../collections.md). |

## Reading and writing

```sh
picsetgo -o app.icns source.png
picsetgo -o app.png app.icns
```

ICNS import uses the largest readable icon rendition. It reads embedded PNG
and JPEG 2000 images, ARGB and classic monochrome, indexed and RGB icons with
their transparency masks. Export generates ten
standard and Retina representations, from 16×16 to 1024×1024 pixels, with
8-bit alpha. Each representation fits the source proportionally inside a
square with transparent padding. The two smallest standard slots use ARGB,
and the other slots use PNG. The size set follows [Apple's high-resolution icon guidelines](https://developer.apple.com/library/archive/documentation/GraphicsAnimation/Conceptual/HighResolutionOSX/Optimizing/Optimizing.html).

Import `formats/icns` and use the key `"icns"` with nil export options. When converting a file to the same format, specify the output path with `-o`.

## Metadata

The read-only `metadata/icns` adapter ranks icon headers in collection
order, largest first. `PageIndex` selects one of the `PageCount` renditions.
Use `icns.Adapter{Entry: 1}` for the second rendition. `Variant` gives the
four-character element type. `Technical` describes its encoding and available
alpha information. `Previews` lists each icon's dimensions and payload byte
range. Separate masks are excluded from this list. Inspection accepts up
to 65,536 elements and 1,024 recognized renditions. It leaves compressed
pixel data unverified, so decoding can still fall back to another size.
