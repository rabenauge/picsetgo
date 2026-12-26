# Nintendo 3DS BCLIM and CTPK

[Documentation](../../README.md) · [Format support](../README.md) · [Texture metadata](../../metadata/textures.md)

<!-- formats: bclim ctpk -->

| Operation | Support |
| --- | --- |
| Input | One layout image (`.bclim`) or a package of 2D textures (`.ctpk`) |
| Image collections | CTPK textures in directory order, each followed by its smaller mip levels |
| Output | Convert selected images to other formats. Both 3DS formats are read-only. |

## Import

```sh
picsetgo -o layout.png layout.bclim
picsetgo -collection scene.ctpk
picsetgo -entry 1 -metadata-json scene.ctpk
picsetgo -texture-index 1 -mip-level 1 -o mip.png scene.ctpk
picsetgo -export-all -format png -o textures.zip scene.ctpk
```

By default the decoder opens the first texture at full size. Texture and
mip indices start at zero. The fourth command requires a second texture
with at least one smaller mip level. Use `-entry` with the flat index
from `-collection` to select the same image by a single number.

In Go, import `formats/all` or the individual `formats/bclim` and
`formats/ctpk` packages. Use `bclim.Decode(r)` for a layout image or
`ctpk.DecodeTexture(r, textureIndex, level)` for one surface. Seekable
readers allow direct access. BCLIM stores its identifying header in the
last 40 bytes, so a forward-only reader must reach the end of the file.

In a [collection](../../collections.md), use `SourceIndex` and `Level`
to find a CTPK entry. Pass its `Index` to `Decode` or `Metadata`.
The metadata describes the base texture and its mip chain. The entry
dimensions describe the selected level.

## Pixel layouts and limits

Both decoders read little-endian 8×8 tiles, crop padding and return
8-bit color with straight alpha. Supported layouts are RGBA8, RGB8,
RGBA5551, RGB565, RGBA4444, LA8, HILO8, L8, A8, LA4, L4, A4, ETC1
and ETC1A4. HILO8 maps the high and low bytes to red and green with
blue set to zero. Alpha-only images use white for RGB. ETC1A4 adds
four bits of alpha per pixel to the ETC1 color block.

BCLIM requires the standard orientation. CTPK supports 2D textures
with fully tiled mip levels. A descriptor-relative size table can include
padding between levels. Without a matching table, levels are assumed to
be contiguous. Cubemaps and volume textures
are unsupported. The importers expect standalone files.

See the [layout and texture references](../../references.md) for the
container fields and the 3DS ETC1 byte order.
