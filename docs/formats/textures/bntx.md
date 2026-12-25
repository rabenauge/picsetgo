# Nintendo Switch BNTX

[Documentation](../../README.md) · [Format support](../README.md)

<!-- formats: bntx -->

PicSetGo reads and writes standalone Nintendo Switch `.bntx` files with the `NX` target.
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

## Export a texture

The encoder writes one 2D texture in a version 4 BNTX container with
Tegra block-linear storage. It stores uncompressed RGBA8 with straight
alpha. For a collection, choose a surface with `-entry` or use the default
image. Export creates a new file from that raster. Other textures, layers,
cube faces, original mip levels and user data are omitted.

```sh
picsetgo -o logo.bntx logo.png
picsetgo -bntx-name terrain -bntx-mipmaps 3 -o terrain.bntx terrain.png
picsetgo -bntx-linear -o normals.bntx normals.png
picsetgo -collection terrain.bntx
```

The default name is the input BNTX texture's name or `texture`. A custom
name can contain up to 4096 UTF-8 bytes and must be free of NUL characters.
The base image is limited to 16,384 pixels per axis and the library's
pixel and byte limits apply. Each additional mip level halves both axes,
rounding down to at least one pixel. Generation stops at 1×1. Requesting
more levels returns an error. Filtering uses linear light and premultiplied
alpha to keep fully transparent colors from bleeding into neighboring pixels.

The output defaults to sRGB and respects an input BNTX texture's sRGB flag
or a linear BT.709 KTX2 source. `-bntx-linear` treats the input bytes as
linear data without converting their values. BC6H uses its tone-mapped
sRGB preview. Higher precision is reduced to eight bits per channel.
ASTC and BC compression are available on import only.

In Go, use `bntx.Encode(w, img)` for a single level. The shared encoder
accepts `*bntx.EncodeOptions` for additional settings.

```go
err := picsetgo.Encode(w, img, "bntx", &picsetgo.EncodeOptions{
    FormatOptions: &bntx.EncodeOptions{
        Name: "terrain", Mipmaps: 3, SRGB: new(true),
    },
})
```

In the browser, choose **BNTX** and set **Additional mip levels**, or call
`picsetgoExport("bntx", 3)` after opening an image.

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
alpha selectors are unsupported.

[Texture metadata](../../metadata/textures.md) includes the selected texture
name, format, mip dimensions, channel mapping and storage flags. Header
inspection also works for unknown pixel format IDs. The metadata adapter
is read-only.

The layout follows the [BNTX 4.0.0 structures](https://nintendo-formats.com/libs/nw/bntx.html),
[Switch string pools and relocation tables](https://nintendo-formats.com/libs/switch/binary.html)
and [Tegra block-linear addressing](https://github.com/ScanMountGoat/tegra_swizzle/blob/main/tiling.md).
