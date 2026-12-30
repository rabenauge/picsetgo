# OpenRaster

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: openraster -->

| Operation | Support |
| --- | --- |
| Input | OpenRaster layered image import (`.ora`) |
| Output | OpenRaster editable raster-layer documents (`.ora`) |
| Image collections | The composite comes first, followed by PNG-backed layers and an optional thumbnail. Each layer has a name, dimensions and canvas offsets. See [entry selection](../collections.md). |

## Reading and writing

PicSetGo reads and writes OpenRaster (`.ora`) in Pure Go. Converting a
raster-layer document back to OpenRaster keeps its layers, groups, names,
offsets, opacity, visibility, blend mode settings and 8- or 16-bit image
data with alpha. Exporting an ordinary image creates one editable layer.
OpenRaster exports include the rendered canvas and a thumbnail.

```sh
picsetgo -o preview.png artwork.ora
picsetgo -o new-artwork.ora drawing.png
picsetgo -o copy.ora artwork.ora
```

For PNG output PicSetGo uses the saved canvas. For older archives without a
saved canvas it can compose normal alpha-blended raster layers.
Documents with vector, text or filter layers can be viewed through their saved
canvas. Editable OpenRaster export supports raster layers and groups.
PNG color profiles are discarded when re-encoding image data.

Import `formats/openraster` or `formats/all` to register the codec as
`openraster`. In Go, the decoded `*openraster.Document` is stored in the
image's `Hardware` field and the rendered canvas in `Image`. Update the
canvas as well when editing a layer programmatically.

## Document metadata

`picsetgo -metadata-json artwork.ora` reads `stack.xml` without opening the
layer images. The `document` section reports canvas size, declared resolution
in pixels per inch and the presence of a saved canvas and thumbnail. The
layer list includes groups in document order with nesting depth, local
visibility, opacity from 0 to 1 and the OpenRaster blend mode. The layer
count excludes groups.

The [metadata reader](../metadata/reading.md) retains the original XML
and checks the headers of `Thumbnails/thumbnail.png` and `mergedimage.png`
when present. Reading metadata does not validate pixels. A thumbnail with
a readable PNG header can be selected as the final `preview` entry, subject
to a 16 MiB limit on both the compressed and expanded ZIP member. Metadata
inspection is read-only and accepts up to 4 MiB of XML.
