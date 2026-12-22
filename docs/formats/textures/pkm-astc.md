# PKM and ASTC

[Documentation](../../README.md) · [Format support](../README.md)

<!-- formats: pkm astc -->

| Operation | Support |
| --- | --- |
| Input | Standalone ASTC 2D LDR textures (`.astc`) and PKM 1.0/2.0 ETC/EAC textures (`.pkm`) |

## Reading

Open `.pkm` and `.astc` files directly in the WASM demo or convert them with the CLI:

```sh
picsetgo -o preview.png texture.pkm
picsetgo -o preview.png texture.astc
```

PKM 1.0 stores ETC1. PKM 2.0 also supports ETC2 RGB, 1-bit or 8-bit alpha,
and EAC R11/RG11. In the 8-bit preview, signed EAC maps −1 to 0, zero to 128
and +1 to 255. Standalone ASTC files carry no color profile, so PicSetGo uses
linear LDR decoding. KTX and PVR can also specify sRGB.
[ASTC decoder source and license](../../../internal/texturemobile/astcblock/NOTICE)

See the [metadata adapter reference](../../metadata/adapters.md) for field support and editing restrictions.

See [texture metadata](../../metadata/textures.md) for layout information and native declarations.
