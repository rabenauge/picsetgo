# KTX2

[Documentation](../../README.md) · [Format support](../README.md)

<!-- formats: ktx2 -->

| Operation | Support |
| --- | --- |
| Input | Khronos KTX2 2D textures with BC1–BC7, PVRTC1/2, ETC2, EAC, ASTC 2D LDR, uncompressed pixels and mipmaps (`.ktx2`) |
| Output | Khronos KTX2 2D textures with RGBA8 or PVRTC2 compression and optional mipmaps (`.ktx2`) |
| Image collections | The largest level is the base texture. Smaller mip levels can be decoded separately. See [entry selection](../../collections.md). |

## Reading and writing

PicSetGo reads single 2D Khronos textures with Vulkan BC1–BC7, PVRTC1/2, ETC2, EAC, ASTC 2D LDR or
uncompressed 8-bit color. PVRTC1 supports the 2- and 4-bit UNORM and sRGB
formats with power-of-two dimensions. PVRTC2 supports both bitrates and transfer
functions, including textures with non-power-of-two dimensions. Texture levels can be stored as-is or wrapped in
Zstandard or zlib. The default import uses level 0. Pass `-mip-level N` or
call `ktx2.DecodeMipLevel(reader, N)` to select a stored level. BC6H retains
native half-float RGB in `*ktx2.FloatImage` and provides a tone-mapped 16-bit
image preview.

```sh
picsetgo -o preview.png texture.ktx2
picsetgo -mip-level 2 -o mip2.png texture.ktx2
picsetgo -o texture.ktx2 source.png
picsetgo -ktx2-mipmaps 3 -o mipmapped.ktx2 source.png
```

By default, export writes one uncompressed `VK_FORMAT_R8G8B8A8_SRGB` texture with straight
8-bit alpha. When re-exporting a decoded UNORM texture marked as linear BT.709,
the encoder converts its RGB samples to sRGB. `-ktx2-mipmaps N` adds N levels
after the base image, averaging the covered pixels in linear light with
premultiplied alpha. In Go,
import `formats/ktx2` or `formats/all` to register the codec and pass
`*ktx2.EncodeOptions` in `picsetgo.EncodeOptions.FormatOptions` to set the
additional mip count. Set `PVRTC2BPP` to 2 or 4 to use lossy PVRTC2 compression
for every stored level, including partial edge blocks. For example:

```sh
picsetgo -ktx2-pvrtc2-bpp 4 -o texture.ktx2 source.png
```

The decoder supports single 2D textures, including BasisLZ-compressed ETC1S
and UASTC LDR 4×4 stored directly or with Zstandard or zlib compression.

See the [metadata adapter reference](../../metadata/adapters.md) for field support and editing restrictions.

See [texture metadata](../../metadata/textures.md) for layout information and native declarations.
