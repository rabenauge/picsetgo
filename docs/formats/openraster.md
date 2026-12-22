# OpenRaster

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: openraster -->

| Operation | Support |
| --- | --- |
| Input | OpenRaster layered image import (`.ora`) |
| Output | OpenRaster editable raster-layer documents (`.ora`) |
| Image collections | The composite comes first, followed by PNG-backed layers. Each layer has a name, dimensions and canvas offsets. See [entry selection](../collections.md). |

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
