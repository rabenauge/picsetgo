# PlayStation Vita GXT

[Documentation](../../README.md) · [Format support](../README.md) · [Texture metadata](../../metadata/textures.md#playstation-vita-gxt)

<!-- formats: gxt -->

| Operation | Support |
| --- | --- |
| Input | Standalone PlayStation Vita GXT v3 (`0x10000003`, `.gxt`) with 2D textures |
| Image collections | Base image and smaller mip levels of each texture, in directory order |
| Metadata | Read-only texture descriptors including format, channel order, mip levels and palette information |
| Output | Convert selected images to another format such as PNG |

## Selecting a texture

```sh
picsetgo -o first.png atlas.gxt
picsetgo -collection atlas.gxt
picsetgo -entry 2 -metadata-json atlas.gxt
picsetgo -texture-index 1 -mip-level 1 -o detail.png atlas.gxt
picsetgo -export-all -format png -o textures.zip atlas.gxt
```

All indices start at zero. The first command converts the first texture
at full resolution. The fourth command selects the first smaller mip of
the second texture, if present. Use the flat indices from `-collection`
with `-entry` for both image and metadata selection.

In Go, import `github.com/rabenauge/picsetgo/formats/gxt` and call
`gxt.DecodeTexture(r, textureIndex, level)`. On a seekable input this
reads the header, selected descriptor, selected mip and any palette it
uses. `gxt.DecodeConfig(r)` needs the first 64 bytes only.

Alternatively, import `formats/all` and use the [collection API](../../collections.md).
Find the desired `SourceIndex` and `Level`, then pass the entry's `Index`
to `Decode` or `Metadata`. The latter reports the whole texture's mip
chain. The selected level's width and height are in the entry.

## Pixel formats and limits

- P4 and P8 use the texture's index into the embedded bank of 16- or
  256-color palettes. Each mip uses the same palette. The decoder expands
  indices to straight RGBA and preserves palette alpha.
- Direct color includes U8, U8U8, U8U8U8, U8U8U8U8, 4444, 1555, 5551
  and 565. GXM channel selectors control color order, replication and
  constant components.
- Compressed input includes BC1–BC5, ETC1, PVRTC1 and PVRTC2 at 2 or
  4 bits per pixel. Signed BC4 and BC5 channels map to the byte range.
- Supported layouts include linear, Morton order and power-of-two padded
  Morton order. Uncompressed input also supports 32×32 tiles and
  single-level linear textures with a row stride. For linear mip chains
  the decoder checks padded dimensions and eight-pixel row alignment
  first, then tries tighter packing if the declared data is smaller.

Older GXT versions, cube maps, floating-point and YUV textures, sprite
subregions and GXT writing are unsupported. Extract embedded GXT files
from their enclosing archive before opening them.

See the [VitaSDK header](https://docs.vitasdk.org/gxt_8h_source.html) and
[GXM format definitions](https://docs.vitasdk.org/gxm_8h_source.html).
