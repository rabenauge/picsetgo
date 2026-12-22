# Basis Universal

[Documentation](../../README.md) · [Format support](../README.md)

<!-- formats: basis -->

| Operation | Support |
| --- | --- |
| Input | Basis Universal ETC1S and UASTC LDR 4×4 textures with mipmaps (`.basis`, `.ktx2`) |
| Image collections | Choose a mip level from a supported 2D texture. For KTX2 containers see [KTX2](ktx2.md). See [entry selection](../../collections.md). |

## Reading

Open a single 2D ETC1S or UASTC LDR 4×4 texture from a `.basis` or `.ktx2`
file in the CLI or WASM demo. Both support alpha and stored mipmaps.
Pass `-mip-level N` to select a level, with level zero showing the largest
image. ETC1S textures must include their codebooks.

```sh
picsetgo -o preview.png texture.basis
picsetgo -mip-level 2 -o detail.png texture.ktx2
```

[Decoder source and attribution](../../../internal/basiscodec/NOTICE)

See the [metadata adapter reference](../../metadata/adapters.md) for field support and editing restrictions.

See [texture metadata](../../metadata/textures.md) for layout information and native declarations.
