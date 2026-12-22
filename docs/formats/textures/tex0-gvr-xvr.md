# Wii TEX0 and Sega GVR and XVR

[Documentation](../../README.md) · [Format support](../README.md)

<!-- formats: tex0 gvr xvr -->

| Operation | Support |
| --- | --- |
| Input | Wii TEX0, Sega GVR and Sega XVR standalone textures (`.tex0`, `.gvr`, `.xvr`) |

## Reading

The importer reads the full-resolution image of a standalone texture.

- **TEX0** reads Wii BRRES texture sections in versions 1, 2 and 3. It uses
  the same GX decoder as TPL and BTI for all eleven pixel formats. Indexed
  C4, C8 and C14X2 textures use a companion PLT0 palette (version 1 or 3).
  [TEX0 layout](https://mkwiiki.org/wiki/TEX0)
- **GVR** reads Sega `GVRT` textures, including files with a leading `GCIX`
  or `GBIX` global index. It supports grayscale, intensity with alpha,
  RGB565, RGB5A3, RGBA8, CMPR and indexed C4/C8. Indexed textures can carry
  their own palette or use a separate GVP file. For a multi-bank GVP the
  importer uses the first bank. It interprets palette entries as standard
  GX IA8, RGB565 or RGB5A3. Some Sonic Adventure assets give the same format
  IDs game-specific meanings. [Sega texture formats](https://sadocs.unreliable.network/wiki/Texture_Editor)
- **XVR** reads Sega Xbox and PC textures, including `XVRT` and Xbox-specific
  `PVRT` layouts. Supported XVRT pixels include packed 16- and 32-bit color,
  8-bit alpha (A8) and DXT1, DXT3 and DXT5 blocks. Xbox PVRT supports
  linear and swizzled packed color. Its DXT1 through DXT5 layouts reuse the DDS block
  decoder, including conversion from premultiplied alpha for DXT2 and DXT4.
  [SA Tools XVR reader](https://github.com/X-Hax/sa_tools/blob/master/Libraries/TextureLib/XVR/XvrTexture.cs)
  and [Sonic Riders texture layout](https://github.com/Sewer56/SonicRiders.Index/blob/master/docs/files/template/PVRTTexture.bt)

```sh
picsetgo -o preview.png texture.xvr
picsetgo -palette colors.plt0 -o preview.png texture.tex0
picsetgo -palette colors.gvp -o preview.png texture.gvr
```

In Go, import `formats/all` or the individual format package. Use
`picsetgo.DecodeWithPalette(textureBytes, paletteBytes)` for a separate
palette. In the browser converter, select both files together. Its JavaScript
API also accepts `picsetgoConvert(textureBytes, "png", paletteBytes)`.

See the [metadata adapter reference](../../metadata/adapters.md) for field support and editing restrictions.

See [texture metadata](../../metadata/textures.md) for layout information and native declarations.
