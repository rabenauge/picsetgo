# PCX

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: pcx -->

| Operation | Support |
| --- | --- |
| Input | PCX decoder for 1-bit monochrome, packed 2/4-bit indexed, planar EGA/CGA, 8-bit indexed, and 24-bit RGB images |

[DCX documents](dcx.md) use this decoder for each embedded PCX page.

## CLI example

```sh
picsetgo -o drawing.png drawing.pcx
```

## Limitations

The PCX decoder supports RLE-compressed 1-bit monochrome, packed 2/4-bit
indexed, 2/3/4-plane EGA/CGA-style indexed, 8-bit VGA-palette indexed, and
24-bit RGB files. Non-standard uncompressed PCX variants are not decoded yet.
