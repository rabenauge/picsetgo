# GameCube and Wii TPL

[Documentation](../../README.md) · [Format support](../README.md)

<!-- formats: tpl -->

| Operation | Support |
| --- | --- |
| Input | GameCube/Wii TPL textures with palettes and mipmaps (`.tpl`) |
| Output | GameCube/Wii TPL textures in all eleven GX pixel formats (`.tpl`) |
| Image collections | Entries are grouped by texture. `SourceIndex` identifies the texture, and `Level` identifies the mipmap. See [entry selection](../../collections.md). |

## Reading and writing

PicSetGo reads and writes standard GameCube and Wii Texture Palette Library
files in Pure Go. Supported GX pixel formats include I4, I8, IA4, IA8, RGB565,
RGB5A3, RGBA8, C4, C8, C14X2 and CMPR. Indexed textures support IA8, RGB565
and RGB5A3 palettes. I4 and I8 use intensity for both gray and alpha,
following GX sampling. CMPR uses 1-bit alpha.

```sh
picsetgo -o preview.png textures.tpl
picsetgo -texture-index 1 -mip-level 2 -o mip2.png textures.tpl
picsetgo -o new-texture.tpl source.png
picsetgo -tpl-format cmpr -tpl-mipmaps 3 -o compressed.tpl source.png
picsetgo -tpl-format c8 -tpl-palette rgb5a3 -o indexed.tpl source.png
```

The default import selects texture 0 and mip level 0. `-info-json` reports the
texture count, selected format, mipmap count and GX sampling parameters.
The default export writes one RGBA8 texture, preserving 8-bit RGB and alpha.
Other layouts can reduce precision or quantize the palette. Exports are
limited to 1–1024 pixels per axis for GX compatibility. Mipmap generation
requires both dimensions to be powers of two. `-tpl-mipmaps N` adds N
levels after the base image.

Import `formats/tpl` or `formats/all` to register the format. In Go, use
`tpl.Open` to inspect an archive and select a texture and mip level.
`tpl.EncodeTextures` writes several textures with their own pixel formats,
palettes, mip levels and sampling parameters. The shared export registry
accepts `*tpl.EncodeOptions` for single-texture export. The codec handles
standalone TPL files. Extract textures from U8 or SZS archives before import.

See the [metadata adapter reference](../../metadata/adapters.md) for field support and editing restrictions.

See [texture metadata](../../metadata/textures.md) for layout information and native declarations.
