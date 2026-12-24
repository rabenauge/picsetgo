# Nintendo Switch BNTX

[Documentation](../../README.md) · [Format support](../README.md)

<!-- formats: bntx -->

PicSetGo reads standalone Nintendo Switch `.bntx` files with the `NX` target.
The default image is the base level of texture 0, layer 0. A file can contain
several named textures with different pixel formats.

## Select a surface

```sh
picsetgo -collection materials.bntx
picsetgo -texture-index 1 -mip-level 2 -o mip.png materials.bntx
picsetgo -entry 3 -metadata-json materials.bntx
picsetgo -entry 3 -o surface.png materials.bntx
```

All indices start at zero. The texture and mip flags select the first layer.
Use the entry index from `-collection` to select any layer or cube face.
[Collection entries](../../collections.md) are ordered by texture
(`SourceIndex`), then array layer or cube face (`Layer`), then mip level
(`Level`). Level 0 is the largest image.

In Go, import `github.com/rabenauge/picsetgo/formats/bntx` or register all
formats with `formats/all`. For direct access, use
`bntx.DecodeTexture(r, index, level)` or
`bntx.DecodeLayer(r, index, layer, level)`. With a seekable input that
implements `io.ReaderAt`, the decoder reads the selected surface and its
directory information. Other streams are buffered up to the input limit.

## Pixel formats

| Storage | Supported imports |
| --- | --- |
| ASTC | All 14 two-dimensional LDR footprints from 4×4 to 12×12, linear and sRGB |
| BC1, BC2, BC3, BC7 | UNORM and sRGB |
| BC4, BC5 | UNORM and SNORM, with signed samples mapped to the byte range |
| BC6H | Signed and unsigned half-float RGB. Use `RGBAFloat32At` on `*bntx.FloatImage` for HDR values. The standard image view shows a tone-mapped preview. |
| Uncompressed | R8, RG8, RGBA8 and BGRA8 UNORM, plus RGBA8 and BGRA8 sRGB |

The decoder reads Tegra block-linear and pitch-linear surfaces and applies
the declared channel selectors. Arrays and cubemaps use equal-sized layers.
Volume textures, multisampling, ASTC HDR blocks and BC6H with nonopaque
alpha selectors are unsupported. BNTX has no encoder or metadata editor.

[Texture metadata](../../metadata/textures.md) includes the selected texture
name, format, mip dimensions, channel mapping and storage flags. Header
inspection also works for unknown pixel format IDs.

The layout follows the [BNTX structures](https://github.com/aboood40091/BNTX-Editor/blob/master/structs.py)
and [Tegra block-linear addressing](https://github.com/ScanMountGoat/tegra_swizzle/blob/main/tiling.md).
