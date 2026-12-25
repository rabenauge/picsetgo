# PlayStation 4 GNF

[Documentation](../../README.md) · [Format support](../README.md)

<!-- formats: gnf -->

PicSetGo reads standalone GNF version 2 files with the four-byte signature
`GNF ` (including the trailing space). The default image is the base level
of the first texture's first face.

## Import

```sh
picsetgo -collection materials.gnf
picsetgo -texture-index 1 -mip-level 2 -o detail.png materials.gnf
picsetgo -entry 3 -metadata-json materials.gnf
picsetgo -entry 3 -o face.png materials.gnf
```

[Collection](../../collections.md) entries are ordered by texture, cube
face, then mip level. All indices start at zero. In Go, use
`gnf.DecodeTexture(r, index, level)` for the first face or
`gnf.DecodeFace(r, index, face, level)` for a specific face. Seekable inputs
with `ReadAt` allow direct access to the selected surface.

| Storage | Supported input |
| --- | --- |
| 2D and cubemap | Thin 1D tile mode 13, with or without power-of-two padding |
| Linear aligned mode 8 | Single-level 2D textures |
| Color | RGBA8, BC1, BC2, BC3 and BC7, linear or sRGB |
| Other blocks | BC4 and BC5 UNORM/SNORM, BC6H unsigned or signed half-float RGB |

Channel selectors can reorder components, repeat a channel or supply zero
or one. This includes BGRA and opaque BGRX. BC6H retains its RGB samples in
`*gnf.FloatImage` and requires opaque alpha. Arrays, volumes, multisampling,
other tile modes and separate data files are unsupported.

## Export

```sh
picsetgo -o albedo.gnf albedo.png
picsetgo -gnf-compression bc7 -gnf-mipmaps 3 -o albedo.gnf albedo.png
picsetgo -gnf-compression bc5 -o normals.gnf normals.png
picsetgo -gnf-compression bc6h-sf16 -o sky.gnf sky.exr
```

The encoder writes one 2D texture with a 256-byte header. RGBA8 is the
default. All BC choices use lossy 4×4 block compression. Choose a format
based on the channels you need to keep.

| `-gnf-compression` or `Compression` | Bits per pixel | Stored values |
| --- | ---: | --- |
| `rgba8` | 32 | Uncompressed RGB and straight alpha |
| `bc1` | 4 | RGB and binary alpha. Values below 128 become transparent black |
| `bc2` | 8 | RGB and four bits of alpha per pixel |
| `bc3` | 8 | RGB and interpolated alpha |
| `bc4` | 4 | Linear red channel (UNORM) |
| `bc5` | 8 | Linear red and green channels (UNORM) |
| `bc6h` or `bc6h-uf16` | 8 | Unsigned linear HDR RGB. Negative values clamp to zero |
| `bc6h-sf16` | 8 | Signed linear HDR RGB |
| `bc7` | 8 | RGB and alpha, using mode 5 or 6 per block |

Rates exclude padding. Each tile holds 8×8 pixels for RGBA8 or 8×8 blocks
for BC. Incomplete blocks repeat the nearest edge pixel. Small mip levels
still occupy a full tile. Maximum width and height are 16384 pixels each.
The general image and file size limits also apply to padded output.
Export uses the selected raster and creates a fresh single-texture file.

```go
err := picsetgo.Encode(w, img, "gnf", &picsetgo.EncodeOptions{
    FormatOptions: &gnf.EncodeOptions{Compression: "bc7", Mipmaps: 3},
})
```

Import `github.com/rabenauge/picsetgo/formats/gnf` for `gnf.Encode` and
the typed options. The default adds no levels. The maximum number of
additional levels is floor(log2(max(width, height))). Each level is
filtered before compression, using linear light and premultiplied alpha
for color textures.

- RGBA8, BC1–BC3 and BC7 preserve a DDS, GNF or BNTX transfer declaration and
  recognize linear KTX2 input. Other images and tone-mapped BC6H previews
  default to sRGB. Set `SRGB` to a boolean pointer to override the declaration
  or use `-gnf-linear` for linear input.
- BC4 and BC5 ignore alpha and treat the stored channels as linear data.
  Missing color channels read back as zero. Explicit `SRGB: new(true)`
  is invalid for these formats.
- BC6H uses mode 11. Native floating-point inputs such as OpenEXR and
  decoded BC6H textures retain their linear HDR range through mip generation.
  Integer sRGB inputs are converted to linear light unless declared linear.
  BC6H discards alpha. All other encoders in this table use the SDR preview
  for HDR input.

In the browser, choose **GNF compression** and **Additional mip levels**.
The [WebAssembly API](../../wasm.md#export-settings) accepts
`picsetgoExport("gnf", {compression: "bc7", mipmaps: 3})`.

## Metadata and references

The [read-only adapter](../../metadata/textures.md#playstation-4-gnf)
reports the selected descriptor. Image export builds a new descriptor.
See the [GNF descriptor fields](https://docs.rs/sony-gnf/latest/sony_gnf/model/struct.Descriptor.html),
[thin surface layout](https://docs.rs/sony-gnf/latest/sony_gnf/geom/index.html)
and [GPU resource fields](https://github.com/shadps4-emu/shadPS4/blob/main/src/video_core/amdgpu/resource.h).

The encoder uses the [BC6H format](https://learn.microsoft.com/en-us/windows/win32/direct3d11/bc6h-format)
and [BC7 mode definitions](https://learn.microsoft.com/en-us/windows/win32/direct3d11/bc7-format-mode-reference).
