# Read source metadata

[Documentation](../README.md) · [Metadata](README.md)

Use `-metadata` for a summary or `-metadata-json` for the complete metadata
model, including base64-encoded native blocks. These commands bypass the
pixel decoder. The input format is detected from the contents. Use
`-metadata-format tga` for legacy TGA files without the identifying footer.
Selective builds include metadata adapters for the chosen `FORMATS` packages.

```sh
picsetgo -metadata photo.jpg
picsetgo -metadata-json picture.iff
picsetgo -entry 1 -metadata-json scan.tiff
```

To save normalized fields for later import, use `-export-metadata-json`.
For a JSON Lines inventory, use `-metadata-batch -metadata-json` with a
directory. See [sidecars and batches](sidecars.md) for examples and limits.

See the [Go API](api.md) for `ReadFile` and the [adapter reference](adapters.md) for supported fields. Use [entry metadata](../collections.md) to inspect a page, part, texture or frame.

- [TIFF and BigTIFF](../formats/tiff.md#metadata) share the `tiff` key.
  BigTIFF reports `variant` as `BigTIFF` and `technical.formatVersion` as
  `43`. Use `pageIndex` and `pageCount` to identify the selected page.
- [JPEG-LS](../formats/jpegls.md) reads comments before the first scan into `fields.comments` and reports NEAR in `technical.compression`.
- [Scitex CT](../formats/scitex.md) maps the image name to `fields.title` and keeps the original header as a native block.
- [Pixar Raster](../formats/pxr.md) exposes the fixed header in `pxr` and the inline label in `fields.description`.
- [MPO](../formats/mpo.md) reports the selected JPEG view in `mpf`, with
  zero-based `pageIndex` and the total `pageCount`.
- [Ultra HDR JPEG](../formats/jpeg.md#ultra-hdr) uses `jpeg` and reports
  gain map parameters in `hdr.gainMap`.
- [SER](../formats/ser.md#metadata) exposes frame timestamps in `ser.timestampUTC`.
- [XISF](../formats/xisf.md#metadata) exposes `xisf.properties`, `xisf.fileProperties` and `xisf.keywords`.
- [FITS](../formats/fits.md#metadata) exposes observation data in `fits.keywords`.
  Look in `fits.primaryKeywords` for the primary header of an image extension.
- [GTX and XTX](textures.md#gtx-bflim-xtx-and-txtr), [GXT](textures.md#playstation-vita-gxt), [CTPK](textures.md#nintendo-3ds-bclim-and-ctpk), [GNF](textures.md#playstation-4-gnf) and [BNTX](textures.md#nintendo-switch-bntx) report the selected texture in
  `texture`. The entry descriptor identifies its layer and mip level.

## Native blocks

`Metadata.Native` contains [`NativeBlock` records](../../metadata/model.go).
`Standard` identifies the native convention and `Name` identifies the
record. Names can repeat, as with IFF `ANNO`. A nil `Frame` means global
metadata. Otherwise it gives a zero-based frame index. `Source` can
identify an auxiliary image. For example, the XMP and ISO 21496-1 packets
from an [Ultra HDR gain map](../formats/jpeg.md#ultra-hdr) have
`Source == "GainMap"`.

`Data` holds the payload exposed by the adapter. JSON encodes it as
base64. Treat the full report as sensitive. [JSON sidecars](sidecars.md)
omit native blocks and ICC bytes.

## Pages and embedded previews

For DCX, MPO, TIFF, BigTIFF, JPEG XR and OpenEXR, use `PageCount` and
the zero-based `PageIndex` for the selected page, view or part. With a
[collection](../collections.md), use the same entry index for `Metadata(i)`
and `Decode(i)` to inspect and render the same entry.

The [Camera RAW adapter](../formats/camera-raw.md) lists stored previews
in `Metadata.Previews`. Each `PreviewInfo` identifies the format, source,
dimensions and orientation when known. `Offset` and `Size` describe the
original byte range when the preview occupies a single range. Sensor
dimensions in `Camera.SensorWidth` and `Camera.SensorHeight` are in
pixels. Their product is `Camera.SensorResolution`.

Other formats expose related information separately. Use
`Texture.MipmapLevels` for [texture levels](textures.md) and
`Animation.FrameMetadata[i].SourceIndex` for the icon behind an ANI step.
For JPEG and PSD/PSB, look for `preview` entries in the collection.
Use [bounded previews](../previews.md) to render a fitted image.

## Metadata sources and conflicts

`-metadata` and `-metadata-json` show the chosen fields and the decoded
declarations in `fieldSources`. For example, JPEG prefers XMP authors
over IPTC and EXIF authors. In Go, `m.SourcesFor(metadata.Authors)` returns
a snapshot in priority order. `selected` marks the chosen declaration.
Where a single native block supplies the values, `nativeIndex` can link to
the zero-based entry in `native`. Opaque data stays in the native blocks.

`conflicts` lists fields with different ordered value lists in the same file.
An empty string counts as a value. Multiple authors in a single list and
identical copies in several packets are both valid. IFF ANIM reports frame
text separately in `frameSources` and `frameConflicts` by zero-based index.
Source values may contain personal data, including values hidden by another
standard. Review inspection output before sharing it.

## Technical image information

`-metadata-json` and `Metadata.Technical` expose header information without
decoding pixels. `mimeType` follows the detected format. `fileSize` is the
remaining image size in bytes when known. `formatVersion`, `byteOrder`,
`compression`, `lossless`, `interlaced` and `gamma` depend on the format.
An omitted boolean means unknown. A stored value of `false` is explicit.

`bitDepth` gives uniform sample precision. `bitsPerChannel` lists individual
precisions, including mixed layouts such as RGB 5/6/5. `bitsPerPixel` describes
the nominal pixel layout. `channelCount`, `colorModel`, `paletteSize`,
`hasAlpha` and `alphaMode` report available channel and transparency details.
An auxiliary alpha image may be separate from the primary channels.
For multi-page images these properties refer to the selected page or part.
Use [adapter capabilities](../capabilities.md#query-metadata-capabilities)
to find editable declarations. For example, PNG and TGA can store gamma
changes, and some DDS headers support alpha mode changes. Editing a
declaration leaves the encoded samples unchanged.

## Retro graphics

In `Metadata.Retro`, `Platform`, `Hardware` and `Chipset` identify the
system family, model and graphics hardware. `DisplayMode`, `ModeID` and
`VideoStandard` describe its display settings. `Metadata.Hardware` and
`DecoderFields` retain the decoder's own data separately.

| Retro fields | Interpretation |
| --- | --- |
| `NativeWidth`, `NativeHeight` | Logical pixels before display scaling |
| `PageWidth`, `PageHeight` | Nominal screen or virtual canvas |
| `CellWidth`, `CellHeight` | Native pixels sharing one set of attributes |
| `Bitplanes`, `Masking`, `TransparentIndex` | Color planes excluding the mask, masking method and optional color key |
| `LoadAddress`, `Hotspot`, `Overscan` | Target memory address, signed position in native pixels and overscan flag |
| `ColorRegisters`, `Palette` | Stored register numbers and packed values, and display colors in palette order |
| `BorderColor`, `BackgroundColor` | Native color codes when the file declares them |

Register numbers can be sparse. Keep them separate from palette indices.
Pixel aspect ratio and interlace belong to `Metadata.Technical`.

The [screen adapters](../../metadata/retro/adapter.go) also report
native graphics information without rendering the image.

| Keys | Information |
| --- | --- |
| `degas`, `neochrome` | ST resolution, bitplanes, all 16 original palette words and the active display palette. Display colors follow the bundled ST decoder. The raw words retain extra bits. |
| `atari8-scr` | Graphics 0 screen and character cell dimensions. The file supplies no palette. |
| `koala`, `artstudio`, `doodle` | C64 load address when present, bitmap and screen offsets, color RAM, background or border color when stored. Koala's 160 logical columns render at 320 pixels. |
| `macpaint` | Version, dimensions, compression and bitmap offset. Native blocks retain the version 2 fill patterns and optional MacBinary header. |
| `zxspectrum-scr` | Screen size, attribute cell dimensions and the bitmap and attribute ranges. |

Some screen layouts have no signature. Automatic detection falls back to
file length after checking stronger signatures. Treat an unexpected screen
match as ambiguous. The metadata adapter accepts up to 1 MiB per file,
including any padding in a compressed DEGAS stream.

```sh
picsetgo -metadata-json testimgs/degas/TITEL.PI1
picsetgo -metadata testimgs/koala/rabenauge.koa
```

## IFF metadata

Use the metadata key `iff` for ILBM, ACBM, PBM, RGB8, RGBN, DEEP and ANIM.
For a DEEP file, `-metadata-json` reports `"format": "iff"` and
`"variant": "DEEP"`. The [image decoder](../formats/retro/amiga.md) uses
the lowercase key `deep`. Portable Bitmap files use the separate
`netpbm` metadata adapter.

For these IFF files, `-metadata` prints a compact `retro=`
summary and up to 64 `retro.cycle[n]` lines with the register range,
direction, state and available timing. Use `-metadata-json` for the full
`retro` object or inspect [`Metadata.Retro`](../../metadata/retro.go) in Go.

```sh
picsetgo -metadata testimgs/iff/ilbm_ham8_aga_gradient.iff
picsetgo -metadata-json testimgs/iff/ilbm_ham8_aga_gradient.iff
picsetgo -metadata-capabilities iff
```

### RGB8, RGBN and DEEP

| FORM | What to look for in `-metadata-json` |
| --- | --- |
| RGB8 | `technical.bitsPerChannel` is `[8, 8, 8, 1]`, totaling 25 bits per pixel. |
| RGBN | `technical.bitsPerChannel` is `[4, 4, 4, 1]`, totaling 13 bits per pixel. |
| DEEP | `technical.bitsPerChannel` follows the element order in `DPEL`. TVPaint element 17 sets `technical.alphaMode` to `premultiplied`. |

RGB8 and RGBN use the final bit for genlock. The reader reports
`alphaMode` as `genlock` and `hasAlpha` as true. These fields describe
the layout. To find out whether any pixel is transparent, decode the image.

For DEEP, `DGBL` supplies the display size, compression and pixel aspect
ratio. `retro.pageWidth` and `retro.pageHeight` keep that display size.
If present, `DLOC` supplies the bitmap's `width` and `height`. The summary
describes the first `DBOD`. Later headers remain available in `native`.
The reader can identify Huffman and JPEG compression even though the
[DEEP decoder](../formats/retro/amiga.md#rgb8-rgbn-and-deep) cannot render them.

### Display modes and native chunks

- `BMHD` supplies native and page dimensions, masking, the transparent index
  when applicable, and bitplane count for planar images. `CAMG` provides the
  mode word and, when identifiable, the video standard and display mode.
  `technical` reports the color model (including indexed, EHB, HAM6, HAM8
  and RGB), pixel aspect ratio and interlace when available. HAM8 identifies
  the AGA chipset. Ambiguous chipset information stays unset.
- `CMAP` supplies the stored RGB values as packed `0xRRGGBB` numbers and
  `#rrggbbaa` colors. Transparency is recorded separately. `GRAB` supplies
  a signed hotspot. No missing colors are synthesized.
- `colorCycling` lists CRNG, CCRT and DRNG declarations in file order.
  Divide `ticks` by `timeBase` for seconds per step when timing is present.
  `active` describes the declaration. Playback can additionally filter
  duplicate or out-of-range cycles.
- `scanlinePalettes` lists PCHG, SHAM and CTBL changes by raster line.
  PCHG supports Huffman compression and alpha. Interlaced SHAM advances
  two scanlines per palette row. CTBL stores RGB444 colors. The adapter
  and pixel decoder share the [IFF parsers](../../internal/iffdata).
- For ANIM, the initial bitmap supplies the display properties. The
  [DPAN declaration](https://wiki.amigaos.net/wiki/ANIM_IFF_CEL_Animations#DPAN)
  is separate from the observed frame count and ANHD timing.
- `nativeComponents` includes frame indices and payload byte ranges.
  `nativeIndex` links to retained chunks such as DEEP's `TVDC` table and
  `DCHG` timing declarations. `BODY`, `DBOD`, `ABIT` and `DLTA` use byte
  ranges alone. Offsets point to the payload, exclude the chunk header
  and may change on edit. The size excludes padding.

Malformed optional chunks can produce warnings while their original
bytes remain available in `Native`. See the [IFF regression tests](../testing.md#iff-retro-metadata).
Retro details are excluded from metadata transfers. Use [native patches](editing.md#native-colors-and-screen-attributes) to edit supported color and attribute components.
See [editing IFF metadata](editing.md#edit-iff-metadata) for text, pixel
aspect ratio and animation timing.

## Inspect an already decoded image

For an image already returned by PicSetGo, use
`github.com/rabenauge/picsetgo/metadata/decoded` to take a snapshot:

```go
m, err := decoded.FromImage(img)
if err != nil {
    return err
}
titles, present := m.Fields[metadata.Title] // A present title may be empty.
```

The snapshot includes decoder fields, public hardware details and warnings.
For IFF text already exposed by the decoder, it also includes native payload
bytes. The original image retains its hardware object for subsequent exports.

## Documents and stored previews

`Metadata.Document` describes the selected canvas in pixels, available
resolution in pixels per inch and optional composite and thumbnail flags.
TIFF and OpenEXR list page or part names in file order. PSD/PSB, Krita and
OpenRaster expose a flattened layer tree. Depth zero is the root level.
Groups do not contribute to the layer count. Visibility is local, opacity is
between 0 and 1 and blend modes keep their native names. Missing optional
properties are unknown. This API does not change layers.

`Metadata.Previews` describes stored images, including JPEG EXIF thumbnails,
Camera RAW previews and lower texture levels. A range is present only for
contiguous data. A missing `valid` means the pixels were not verified.
`metadata.SelectPreview(m.Previews, metadata.PreviewThumbnail, 128, 96)`
returns a list index. Metadata can include header-only representations such
as TIFF SubIFDs and OpenEXR preview attributes. For an independently
decodable entry use [collection selection](../collections.md#embedded-images).
