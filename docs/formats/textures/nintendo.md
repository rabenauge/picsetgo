# Nintendo GTX, BFLIM, XTX and TXTR

[Documentation](../../README.md) · [Format support](../README.md) · [Texture metadata](../../metadata/textures.md#gtx-bflim-xtx-and-txtr)

<!-- formats: gtx bflim xtx txtr -->

PicSetGo reads standalone 2D textures. It opens the largest image of the
first texture by default. All four formats are import-only.

| File | Platform and container | Go selection |
| --- | --- | --- |
| `.gtx` | Wii U GX2, Gfx2 version 6 or 7 | `gtx.DecodeTexture(r, index, level)` |
| `.bflim` | Wii U layout image with a 40-byte FLIM footer | `bflim.Decode(r)` |
| `.xtx` | Switch Tegra X1, NvFD version 1 (file bytes `DFvN`) | `xtx.DecodeTexture(r, index, level)` |
| `.txtr` | Retro Studios GameCube/Wii layout used by Metroid Prime | `txtr.DecodeMipmap(r, level)` |

## Choose an image

```sh
picsetgo -o layout.png layout.bflim
picsetgo -collection atlas.gtx
picsetgo -texture-index 1 -mip-level 1 -o detail.png atlas.gtx
picsetgo -entry 0 -metadata-json scene.xtx
picsetgo -export-all -format png -o textures.zip scene.xtx
picsetgo -mip-level 1 -o small.png surface.txtr
```

All indices start at zero. GTX and XTX list textures in file order.
Each base image precedes its smaller mip levels. TXTR has one such chain.
The third example requires a second texture with at least two levels.
Use the flat index from `-collection` with `-entry` to select an image.

In Go, import `formats/all` or the individual format packages. Each
package provides `Decode` and `DecodeConfig`. Seekable inputs let the
format-specific decoders skip unselected image blocks. Forward-only
pixel input is buffered. BFLIM starts with pixel data, so use the full
file for detection. TXTR lacks a signature. Detection checks dimensions,
palette geometry, mip count and total tile storage, allowing final padding
to a 32-byte boundary. Only GTX and XTX have prefix signatures suitable
for Go's `image.Decode` via `formats/stdimage`.

## Pixel layouts

- GTX and BFLIM support GX2 linear modes 1 and 16, micro tiles (2)
  and thin macro tiles (4–6 and 8–10). Supported formats include
  R8, RG4, RG8, RGB565, RGB5A1, RGBA4, RGBA8, RGB10A2 and BC1–BC5.
  GTX applies its channel selectors. BFLIM maps luminance to grayscale
  and alpha-only samples to white with varying opacity.
- XTX supports Tegra block-linear R8, RG8, RGB565, RGB5A1, RGBA4,
  RGBA8, RGB10A2, BC1–BC7 and 2D ASTC LDR. R8 displays as grayscale
  and RG8 as grayscale with alpha. BC6H retains half-float RGB samples.
- TXTR supports I4, I8, IA4, IA8, RGB565, RGB5A3, RGBA8, CMPR and
  indexed C4, C8 or C14X2 with an embedded IA8, RGB565 or RGB5A3 palette.

RGB10A2 expands to 16-bit channels. Other integer formats return 8-bit
channels with straight alpha. The decoder reports sRGB declarations
without applying a transfer function.

Arrays, cubemaps, volumes, multisampled textures, shader-only Gfx2 files
and newer Retro Studios TXTR containers are unsupported. Extract individual
texture files from game archives before opening them.

See the [container and GPU layout references](../../references.md).
