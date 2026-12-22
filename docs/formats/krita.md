# Krita

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: krita -->

| Operation | Support |
| --- | --- |
| Input | Krita saved canvas import (`.kra`) |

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
