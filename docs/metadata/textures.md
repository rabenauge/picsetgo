# Gaming and GPU texture metadata

[Documentation](../README.md) · [Metadata](README.md)

```sh
picsetgo -entry 2 -metadata-json materials.bntx
picsetgo -metadata texture.vtf
picsetgo -metadata-json atlas.tpl
picsetgo -metadata-json formats/basis/testdata/uastc.basis
```

The full build exposes texture metadata for 26 format keys. DDS, KTX1
and KTX2 support selected edits. The other texture adapters provide
read-only inspection. See [adapter capabilities](adapters.md) for the
available operations.

Read `Metadata.Texture` in Go or `texture` in JSON. Inspection reads the
container headers and metadata tables without validating the pixel payload.
Unknown pixel formats can still expose dimensions, numeric IDs and flags.
For BTI, automatic detection checks the complete file extent because there is
no signature. Use `-metadata-format bti` to inspect a standalone header.
Seekable inputs can skip distant data. On pipes, `metadata/texture` buffers
the required prefix up to 16 MiB.

- `Type` describes the geometry. `IsArray` and `ArraySize` describe layers
  independently, including arrays of cubemaps. `TextureCount` counts images
  or pictures where declared, including VTF frames and Basis images. Layout
  and palette details refer to the first image in a collection.
- `MipmapLevels` includes the base level. A true `HasMipmaps` with no
  `MipmapCount` means the container only signals their presence. Each
  compressed block has a nominal rate of `BitsPerBlock` divided by the
  block's texel count. Fractional rates use `BitsPerPixelExact`.
- `WrapMode` gives per-axis settings and `FilterMode` gives minification
  and magnification settings when available. External palette files are
  separate from the inspected texture.
- `KeyValueMetadata` groups text values by key. `Native` preserves original
  KTX and PowerVR v3 values, including binary data. `decoded.FromImage`
  can only report properties the decoder retained.

Format references include the [Basis file header](https://github.com/BinomialLLC/basis_universal/blob/master/transcoder/basisu_file_headers.h),
[Arm ASTC block sizes](https://github.com/ARM-software/astc-encoder/blob/main/Source/astcenc_percentile_tables.cpp)
and [Valve texture flags](https://github.com/ValveSoftware/source-sdk-2013/blob/master/src/public/vtf/vtf.h).

## PlayStation Vita GXT

Use `Collection.Metadata(i)` for a [GXT](../formats/textures/gxt.md)
entry or `registry.ForEntry("gxt", textureIndex)` for the native texture
index. Both read the texture descriptor without loading pixels or palette
colors. The adapter reports the GXM format, channel selectors, compression
and mip geometry. `NativeFlags` includes the format ID, storage type,
version, flags and texture index. For P4 and P8, `paletteIndex` selects
a palette within the matching bank. `PaletteCount` and `PaletteEntries`
describe that bank. The adapter is read-only.

## PlayStation 4 GNF

Use `Collection.Metadata(i)` for a [GNF](../formats/textures/gnf.md)
entry or `registry.ForEntry("gnf", textureIndex)` for a texture descriptor.
The read-only adapter reports dimensions, format, sRGB, swizzle, BC storage,
face count, mip levels and texture count. `NativeFlags` includes the index,
version, alignment in bytes, format and number codes, resource type, tile mode
and pitch in pixels. Face and level indices belong to the collection entry.
Export writes a new descriptor for one RGBA8 or BC1–BC7 texture.
For BC output, `GPUCompression` identifies the family and `TextureFormat`
distinguishes signed and unsigned BC6H.

## GTX, BFLIM, XTX and TXTR

The [Nintendo texture adapters](../formats/textures/nintendo.md) report
the platform, pixel format and storage details. GTX and BFLIM include the
GX2 tile mode and swizzle bits. XTX reports the block height as a power
of two in `NativeFlags["blockHeightLog2"]`. TXTR reports the GX palette
format and entry count for indexed textures.

For GTX and XTX, pass the texture index to `registry.ForEntry` or the flat
collection index to `Collection.Metadata`. The texture describes the base
image and mip chain. The entry gives the dimensions of the selected level.
Seekable inputs skip image blocks. On pipes the reader scans through the
blocks or, for BFLIM, to the footer. All four adapters are read-only.

## Nintendo 3DS BCLIM and CTPK

The [3DS adapters](../formats/textures/3ds.md) report dimensions, pixel
format, bit depth per pixel, tile order and ETC block details. BCLIM
adds alignment and orientation. Reading its footer on a forward-only
stream scans the input with a fixed-size buffer.

For CTPK, use `Collection.Metadata(i)` for a collection entry or
`registry.ForEntry("ctpk", textureIndex)` for a directory index. Each
texture has its own name, mip levels, type and raw timestamp. The
adapter reads the directory without decompressing pixels. Both adapters
are read-only.

## Nintendo Switch BNTX

By default, the adapter reads the first texture. Use `Collection.Metadata(i)`
for a [BNTX](../formats/textures/bntx.md) entry or
`registry.ForEntry("bntx", textureIndex)` for a texture table index.
`Texture.Name` and `MipmapLevels` describe the selected texture. The entry
descriptor gives the selected level's width, height and layer. `Swizzle`
lists the four output channel sources using `rgba` and constants `0` and
`1`. `NativeFlags` includes the numeric format ID, texture index, tile mode,
layout, alignment and file version. The metadata adapter reads existing files.
The [BNTX encoder](../formats/textures/bntx.md#export-a-texture) writes the
name, color declaration and mip layout of a new texture.

## KTX

The KTX adapters expose declared texture dimensions, layer and face counts,
mipmap dimensions, and OpenGL or Vulkan format identifiers through
`Metadata.Texture`. Each native block carries the original value bytes
for one key. KTX2 also exposes the original Data Format Descriptor.
Use `adapter.WithTextKeys("example.note")` and `ktx.Key("example.note")` to
edit a vendor text value through the registry. `RewriteKeys` accepts
byte slices for vendor keys, including zero-length values.

KTX edits keep the stored texels and mipmaps byte for byte. KTX1 preserves
the file's byte order. KTX2 sorts keys on edits, realigns its data sections
and updates the offsets in the level index. An existing `KTXwriter` becomes
`picsetgo` when the patch leaves the writer field implicit. KTX2 rewrites
cover uncompressed, BasisLZ, Zstandard and ZLIB level layouts with known
alignment. Header-only reads stop after the key/value section. Reads and
rewrites limit the metadata sections to 16 MiB.
[KTX1 specification](https://registry.khronos.org/KTX/specs/1.0/ktxspec.v1.html) ·
[KTX2 specification](https://registry.khronos.org/KTX/specs/2.0/ktxspec.v2.html)

## DDS

[DDS image export](../formats/textures/dds.md#export) writes a fresh DX10
header containing the selected DXGI format, alpha mode and mip level count.
BC4, BC5 and BC6H declare opaque alpha. RGBA8 and BC1–BC3 and BC7 declare
straight alpha. The sRGB flag is part of the DXGI format code.

DDS inspection reads 128 bytes for a legacy file or 148 bytes when the DX10
header is present. It reports the declared mipmap geometry and stores the
original header blocks in `Native`. `Texture.DXGIFormat` retains the on-disk
format ID even when its pixels are outside the decoder's coverage. Legacy
cubemaps list the flagged faces. For DX10 cubemaps, `ArraySize` counts cubes
and `FaceCount` is six per cube. The reported geometry comes from the
headers. [DDS header](https://learn.microsoft.com/en-us/windows/win32/direct3ddds/dds-header) ·
[DDS DX10 header](https://learn.microsoft.com/en-us/windows/win32/direct3ddds/dds-header-dxt10)

DDS edits change how applications interpret the stored texels. They leave
the texture bytes unchanged, so use them to correct declarations. Changing
the alpha mode does not premultiply or unpremultiply samples. Switching
the sRGB flag does not convert colors. Either edit can affect rendering.

```sh
picsetgo -metadata texture.dds
picsetgo -set-metadata alphaMode=Straight -set-metadata sRGB=true -o tagged.dds texture.dds
picsetgo -remove-metadata alphaMode -o reset.dds tagged.dds
```

- In Go, use `dds.AlphaMode` and `dds.SRGB` from `metadata/dds` as patch fields.
  DX10 accepts `Unknown`, `Straight`, `Premultiplied`, `Opaque` and `Custom`.
  Removal resets the three mode bits to `Unknown` and preserves reserved bits.
  The metadata adapter supports `Custom` even though the pixel decoder
  cannot interpret that mode.
- A legacy alpha edit switches between DXT2 and DXT3 or between DXT4 and
  DXT5. Only `Straight` and `Premultiplied` are representable. Private
  channel swizzles are excluded. See
  [Direct3D alpha textures](https://learn.microsoft.com/en-us/windows/win32/direct3d9/textures-with-alpha-channels).
- Set `sRGB` to `true` or `false` for the
  [DXGI](https://learn.microsoft.com/en-us/windows/win32/api/dxgiformat/ne-dxgiformat-dxgi_format)
  UNORM and UNORM_SRGB pairs of RGBA8, BGRA8, BGRX8, BC1, BC2, BC3 and BC7.
  No DX10 header is added to legacy files.

The writer checks that the input can hold all declared mipmaps, array
elements, cube faces and depth slices. It rejects unsupported storage layouts
and copies the entire payload including trailing bytes. Seekable files are
copied in chunks. Forward-only inputs are buffered within the input limit.
DDS has no adapter fields for titles, authors or other descriptive text.
