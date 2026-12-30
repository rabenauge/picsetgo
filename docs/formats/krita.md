# Krita

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: krita -->

| Operation | Support |
| --- | --- |
| Input | Krita saved canvas import (`.kra`) |
| Image collections | The saved canvas comes first, followed by an optional thumbnail. See [entry selection](../collections.md). |

## Reading

Import `formats/krita` or `formats/all` to read a `.kra` document as a single
raster image. The Pure Go decoder reads Krita's saved `mergedimage.png` from
the ZIP archive. The output is a flattened snapshot that preserves the alpha
and sample depth present in that PNG. The `.krz` format omits the required
canvas entry. [Krita file format documentation](https://docs.krita.org/en/general_concepts/file_formats/file_kra.html)

`krita.DecodeConfig` reports the dimensions and color model of the saved canvas.
PicSetGo registers the format as `krita`. The CLI can export the canvas to PNG.
For seekable inputs, PicSetGo uses the ZIP directory to access the document
identification and saved canvas directly. Forward-only readers buffer the
archive to access its directory.

```sh
./picsetgo -o canvas.png document.kra
```

## Document metadata

`picsetgo -metadata-json document.kra` reads `maindoc.xml` without decoding
the canvas or layers. The `document` section reports canvas size, declared
resolution in pixels per inch and the presence of a saved canvas and
thumbnail. Layers and groups appear in document order with names, depth,
local visibility, opacity from 0 to 1 and native blend modes when available.
The layer count excludes groups. Individual layer pixels are unavailable.

The [metadata reader](../metadata/reading.md) also reads titles, subjects,
descriptions, keywords and author names from `documentinfo.xml`. It retains
the original XML and accepts up to 4 MiB per XML member. Metadata inspection
is read-only and can use the document even when the saved canvas is absent.

When present, `preview.png` and `mergedimage.png` supply image dimensions
without pixel validation. A thumbnail with a readable PNG header can be
selected as entry 1, subject to a 16 MiB limit on both the compressed and
expanded ZIP member.
