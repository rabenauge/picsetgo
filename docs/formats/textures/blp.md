# Blizzard BLP

[Documentation](../../README.md) · [Format support](../README.md)

<!-- formats: blp -->

| Operation | Support |
| --- | --- |
| Input | Blizzard BLP1 and BLP2 textures with selectable mipmaps (`.blp`) |
| Image collections | Choose a stored mipmap by its level. See [entry selection](../../collections.md). |

## Reading

Blizzard BLP1 and BLP2 textures share the `.blp` extension. PicSetGo detects
the version from the file signature. It reads JPEG mipmaps with shared headers
and 256-color palettes with 0-, 1-, 4- or 8-bit per-pixel alpha. BLP2 also
supports uncompressed BGRA and DXT1, DXT3, DXT5 and BC5 blocks.
[BLP file format](https://github.com/FernandoS27/WhiteoutLib/blob/master/docs/BLP_FILE_FORMAT_SPECIFICATION.md)

The default import reads the full-resolution image. To extract a smaller
stored mipmap, pass its zero-based index to the CLI or call
`blp.DecodeMipLevel(reader, level)` in Go. The `version`, `pixelFormat`,
`alphaDepth`, `mipmapCount` and `mipmapLevel` metadata describe the texture.

```sh
picsetgo -o texture.png texture.blp
picsetgo -mip-level 1 -o mip1.png texture.blp
```

See the [metadata adapter reference](../../metadata/adapters.md) for field support and editing restrictions.

See [texture metadata](../../metadata/textures.md) for layout information and native declarations.
