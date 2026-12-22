# SGI RGB and Sun Raster

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: sgi sunras -->

| Operation | Support |
| --- | --- |
| Input | SGI RGB and Sun Raster workstation images, including run-length compression (`.sgi`, `.rgb`, `.rgba`, `.bw`, `.ras`, `.sun`, `.sunras`) |

## Reading

SGI RGB reads planar grayscale, grayscale with alpha, RGB and RGBA, with
either verbatim or RLE rows. It retains 8- or 16-bit samples and corrects
the bottom-up row order. A 16-bit SGI image exported to PNG retains its
original channel precision.

Sun Raster reads old, standard, byte-encoded RLE and RGB-order rasters.
The importer handles 1-, 4- and 8-bit grayscale or indexed pixels, planar
RGB palettes, and 24- and 32-bit direct color. In 32-bit files the unused
byte is skipped and the output is opaque.

```sh
picsetgo -o frame.png frame.rgb
picsetgo -o scan.png scan.ras
```
