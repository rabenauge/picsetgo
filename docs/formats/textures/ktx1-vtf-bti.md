# KTX1, VTF and BTI

[Documentation](../../README.md) · [Format support](../README.md)

<!-- formats: ktx1 vtf bti -->

## Input

- Khronos KTX1 2D textures with 8-bit channels, packed 16-bit pixels, BC1–BC7, PVRTC1/2, ETC1/2, EAC or ASTC 2D LDR compression (`.ktx`)
- Valve VTF 7.0–7.6 PC textures, including DXT, ATI1N/ATI2N and Titanfall or Strata Source BC formats (`.vtf`)
- Standalone GameCube/Wii BTI textures in all eleven GX pixel formats, including indexed palettes and CMPR (`.bti`)

## Reading

The default import reads the largest mipmap. KTX1 supports single 2D textures,
honors `KTXorientation` and preserves native BC6H HDR samples. Packed color
formats include RGB565, RGBA4444 and RGB5_A1. KTX1 also reads ETC1, ETC2
(RGB, punch-through alpha or full alpha), signed and unsigned EAC R11/RG11,
and all 14 ASTC 2D LDR block sizes from 4×4 to 12×12. PVRTC1 accepts RGB and RGBA
at 2 or 4 bits per pixel, including their sRGB variants. Each dimension
must be a power of two for PVRTC1. PVRTC2 supports RGBA at both bitrates,
including sRGB and non-power-of-two dimensions. LATC1 imports as grayscale and LATC2 as grayscale
with alpha, each in signed and unsigned variants. AMD 3Dc X imports as red
and 3Dc XY as red and green. Both use zero for the missing color channels
and opaque alpha. The older ATI 3Dc format `0x8837` carries luminance
and alpha, using the same unsigned layout as LATC2.

VTF reads the first frame, cubemap face or volume slice. ATI1N (BC4) imports
as opaque grayscale. ATI2N (BC5) preserves the two stored channels as red
and green, with blue set to zero and opaque alpha. The importer recognizes
ATI2N/ATI1N IDs 34/35 from Alien Swarm and 37/38 from Source SDK 2013.
These IDs have other meanings across branches. PicSetGo uses the ATI
interpretation when the image resource exactly fits the compressed mip chain.

Titanfall VTF supports unsigned BC6H (66) and BC7 (67). Strata Source VTF 7.6
supports R8 (69), BC7 (70), signed and unsigned BC6H (71/72), BC5 (73) and
BC4 (74). The importer reads raw image data and the `AXC` resource for
Deflate or Zstandard compression. BC6H retains native half-float samples
for HDR processing and OpenEXR export.

BTI supports the same GX pixel and palette formats as TPL.

To convert a texture to PNG, pass its path to the CLI.

```sh
picsetgo -o preview.png texture.ktx
picsetgo -o diffuse.png material.vtf
picsetgo -o sprite.png sprite.bti
```

Import `formats/all` in Go, or select `formats/ktx1`, `formats/vtf` or
`formats/bti` individually. PicSetGo recognizes standalone BTI files by their
header and texture layout. The KTX1 and VTF signatures also work with
`image.Decode` and `image.DecodeConfig` through `formats/stdimage`.

See the [metadata adapter reference](../../metadata/adapters.md) for field support and editing restrictions.

See [texture metadata](../../metadata/textures.md) for layout information
and native declarations. [VTF metadata](../../metadata/textures.md#valve-vtf)
is read-only. The reader reports sampling settings and storage flags, including
the declared sRGB bit, without decoding any frame.
