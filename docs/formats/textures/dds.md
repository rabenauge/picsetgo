# DirectDraw Surface

[Documentation](../../README.md) · [Format support](../README.md)

<!-- formats: dds -->

| Operation | Support |
| --- | --- |
| Input | DDS textures with BC1–BC7, DX10 color formats, legacy RGB, luminance, alpha and selectable mipmaps (`.dds`) |
| Image collections | The base texture is followed by the available mip levels. See [entry selection](../../collections.md). |

## Reading

PicSetGo reads BC1–BC7 as single 2D textures. It supports the DX10 UNORM and
sRGB variants of BC1/BC2/BC3/BC7, UNORM and SNORM BC4/BC5, and unsigned and
signed BC6H. Legacy formats include DXT1 through DXT5, ATI1/BC4U/BC4S,
ATI2/BC5U/BC5S, and 24-bit RGB or 32-bit RGB/RGBA with explicit channel
masks. DXT2 and DXT4 share the BC2 and BC3 block layouts respectively.
The importer converts their premultiplied samples to straight alpha.
Compressed mipmaps use complete 4 × 4 blocks at clipped edges.
[Direct3D block compression](https://learn.microsoft.com/en-us/windows/win32/direct3d11/texture-block-compression-in-direct3d-11)

DDS files without a DX10 header also accept `A2XY` (BC5), `BC6H`
(unsigned HDR), and `BC7L` or `BC7\0` (BC7 with a letter L or a final
zero byte). For BC3, the importer restores the RGB channels from the
Compressonator layouts `xGBR`, `RxBG`, `RBxG`, `xRBG`, `RGxB`, `xGxR`
and `A2D5`, including the older tags `GXRB`, `GRXB`, `RXGB` and `BRGX`.
It also reads the layout tag from the private bit-count field of a DXT5 header.
Two-channel layouts produce red and green with zero blue. All these BC3
layouts produce opaque alpha.

Legacy L8 and L16 decode to grayscale at their original precision. A4L4 and
A8L8 carry luminance and alpha. A8 carries alpha with zero RGB. In a DX10
header, R8 and R16 identify a red channel, and RG identifies red and green.

Uncompressed DX10 imports include the following typed color formats.

| Channel layout | Supported types |
| --- | --- |
| R, RG and RGBA | 8- and 16-bit UNORM, SNORM, UINT and SINT. Also 32-bit UINT and SINT, and 16- and 32-bit FLOAT. |
| RGB | 32-bit FLOAT, UINT and SINT |
| RGBA8, BGRA8 and BGRX8 | Linear and sRGB UNORM |
| Packed color and alpha | R10G10B10A2 UNORM/UINT, B5G6R5, B5G5R5A1, B4G4R4A4, A8 UNORM |
| Packed HDR | R11G11B10_FLOAT and R9G9B9E5_SHAREDEXP |

Integer color is scaled across the display range. Channels with 10 or more
bits use a 16-bit Go image and retain that output precision in PNG. Floating-point
textures expose native samples through `(*dds.DXGIFloatImage).RGBAFloat32At`
and a tone-mapped 16-bit sRGB preview through `image.Image`.
[Microsoft DDS programming guide](https://learn.microsoft.com/en-us/windows/win32/direct3ddds/dx-graphics-dds-pguide)

BC4 displays its channel as grayscale. BC5 uses red and green with blue set
to zero. SNORM maps −1 through +1 to 0 through 255 for display. BC6H keeps the
original RGB half-float samples in `*dds.FloatImage`. `RGBAFloat32At` gives
native floating-point values and the standard Go image view produces a tone-
mapped 16-bit sRGB preview. [BC6H and BC7 decoder sources and licenses](../../../internal/ddsbptc/README.md)

For BC1/BC2/BC3/BC7, DX10 straight and unknown alpha modes keep decoded RGB
and alpha. Premultiplied alpha is converted to straight alpha. Opaque mode
forces alpha to 255. The `sRGB` metadata field identifies sRGB variants.
`DecodeConfig` reads 148 bytes for DX10 and 128 bytes for legacy DDS.

The default import returns level 0, the largest image. Pass `-mip-level N`
on the CLI or call `dds.DecodeMipLevel(reader, N)` in Go to select a level.
`mipmapCount` reports the declared count, `mipmapLevels` lists the complete
levels and their dimensions, and `mipmapLevel` identifies the selected image.
Incomplete later levels leave the base image usable. Uncompressed textures
use their declared base pitch, with packed smaller levels by default. Legacy
four-byte row alignment is used when the base pitch and full payload size agree.

DDS readers decode rows or blocks directly into the selected level's pixel
buffer. With a seekable input they read only the header and selected level.
With a forward-only input they scan the remaining bytes to determine which
levels are complete. If the layout of a smaller legacy RGB level depends on
the file length, they temporarily buffer the byte range covering both
possible positions of that level. Each read request is at most 32 KiB.

```sh
picsetgo -info-json texture.dds
picsetgo -mip-level 2 -o mip2.png texture.dds
```

The DX10 path requires a single 2D texture, a supported typed format and a
standard alpha mode. [DDS texture layout](https://learn.microsoft.com/en-us/windows/win32/direct3ddds/dds-file-layout-for-textures)
The [DDS metadata adapter](../../metadata/api.md) also inspects array, cubemap and
volume headers.

See the [metadata adapter reference](../../metadata/adapters.md) for field support and editing restrictions.

See [texture metadata](../../metadata/textures.md) for layout information and native declarations.
