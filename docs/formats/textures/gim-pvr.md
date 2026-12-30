# Sony GIM and PowerVR PVR

[Documentation](../../README.md) · [Format support](../README.md)

<!-- formats: gim pvr -->

| Operation | Support |
| --- | --- |
| Input | Sony GIM and Dreamcast/PowerVR PVR textures (`.gim`, `.pvr`) |

## Reading

Sony GIM imports the first frame at full resolution. It reads RGB565,
RGBA5551, RGBA4444, RGBA8888, indexed color with an embedded palette, and
DXT1, DXT3 and DXT5 including their EXT variants. The importer handles
both header byte orders and PSP-tiled direct-color and indexed textures.

Dreamcast PVR imports linear, twiddled and vector-quantized textures.
The decoder reads RGB565, ARGB1555, ARGB4444 and YUV422. Indexed Dreamcast
textures use a separate PVP palette (`PVPL`). The texture layout distinguishes
Dreamcast PVR from the Sega Xbox files that also begin with `PVRT`.

Imagination PowerVR v2 and v3 import a single 2D surface at full resolution.
Both read ETC1, packed color, PVRTC1 RGB/RGBA and PVRTC2 RGBA at 2 or 4 bits per pixel, and DXT1–DXT5.
Version 2 accepts the five row-major DXT layouts (`0x20`–`0x24`) and the
SDK’s BC1–BC5 layouts (`0x80`–`0x89`), including BC1–BC3 sRGB and signed
BC4/BC5. DXT2 and DXT4 are converted to straight alpha.

Version 3 also reads ETC2, EAC, ASTC 2D LDR, BC4–BC7, 16-bit normalized channels, and 16- or 32-bit
floating-point channels. BC1–BC5 accept the SDK’s unsigned normalized integer
channel type (8), and BC4/BC5 also accept its signed counterpart (9).
BC6H uses linear color with signed (12) or unsigned (13) float samples.
Texture orientation applies to the native HDR samples as well as the preview.
In Go, `pvr.BC6HImage.Pix` holds the original half-float RGB samples and
`pvr.FloatImage.NativeRGBAFloat32At` exposes uncompressed floating-point samples.
[PowerVR container specification](https://docs.imgtec.com/specifications/pvr-file-format-specification/html/topics/pvr-header-format.html)

```sh
picsetgo -o icon.png icon.gim
picsetgo -o material.png material.pvr
picsetgo -palette colors.pvp -o sprite.png sprite.pvr
```

Use the `gim`, `pvr`, `sgi` and `sunras` package names for selective
builds. In Go, `picsetgo.DecodeWithPalette(textureBytes, paletteBytes)`
reads an indexed Dreamcast PVR and its companion palette. For a preview,
handle the [external palette request](../../previews.md#external-palettes) and pass the PVP
bytes in `PreviewOptions.Palette`.

See the [metadata adapter reference](../../metadata/adapters.md) for field support and editing restrictions.

## Native metadata

Use [PowerVR v3 metadata](../../metadata/textures.md#powervr-v3) to list,
add, replace or remove a native block by its numeric FourCC and key. Edits
preserve the encoded mipmaps and unrelated blocks. Changing an orientation
block can change how a decoder displays the texture. PowerVR v2, Dreamcast
PVR and Sony GIM support read-only metadata inspection.
