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

See the [Go API](api.md) for `ReadFile` and the [adapter reference](adapters.md) for supported fields. Use [entry metadata](../collections.md) to inspect a page, part or frame.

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
decoding pixels. `mimeType` follows the detected format. IFF reports indexed, EHB, HAM6, HAM8 or 24-bit RGB data and reads interlace from CAMG when present. `fileSize` is the
remaining image size in bytes when known. `formatVersion`, `byteOrder`,
`compression`, `lossless`, `interlaced` and `gamma` depend on the format.
An omitted boolean means unknown. A stored value of `false` is explicit.

`bitDepth` gives uniform sample precision. `bitsPerChannel` lists individual
precisions, including mixed layouts such as RGB 5/6/5. `bitsPerPixel` describes
the nominal pixel layout. `channelCount`, `colorModel`, `paletteSize`,
`hasAlpha` and `alphaMode` report available channel and transparency details.
An auxiliary alpha image may be separate from the primary channels.
For multi-page images these properties refer to the selected page or part.
These header details are read-only and excluded from metadata transfers.
Use the adapter capabilities to find editable declarations such as orientation.

## Retro graphics

The read-only [screen adapters](../../metadata/retro/adapter.go) also report
native graphics information without rendering the image.

| Keys | Information |
| --- | --- |
| `degas`, `neochrome` | ST resolution, bitplanes, all 16 original palette words and the active display palette. Display colors follow the bundled ST decoder. The raw words retain extra bits. |
| `atari8-scr` | Graphics 0 screen and character cell dimensions. The file supplies no palette. |
| `koala`, `artstudio`, `doodle` | C64 load address when present, bitmap and screen offsets, color RAM, background or border color when stored. Koala's 160 logical columns render at 320 pixels. |
| `zxspectrum-scr` | Screen size, attribute cell dimensions and the bitmap and attribute ranges. |

Some screen layouts have no signature. Automatic detection falls back to
file length after checking stronger signatures. Treat an unexpected screen
match as ambiguous. The metadata adapter accepts up to 1 MiB per file,
including any padding in a compressed DEGAS stream.

```sh
picsetgo -metadata-json testimgs/degas/TITEL.PI1
picsetgo -metadata testimgs/koala/rabenauge.koa
```

For IFF ILBM, ACBM, PBM and ANIM, `-metadata` prints a compact `retro=`
summary and up to 64 `retro.cycle[n]` lines with the register range,
direction, state and available timing. Use `-metadata-json` for the full
`retro` object or inspect [`Metadata.Retro`](../../metadata/retro.go) in Go.

```sh
picsetgo -metadata testimgs/iff/ilbm_ham8_aga_gradient.iff
picsetgo -metadata-json testimgs/iff/ilbm_ham8_aga_gradient.iff
```

- `BMHD` supplies native and page dimensions, masking, the transparent index
  when applicable, and bitplane count for planar images. `CAMG` provides the
  mode word and, when identifiable, the video standard and display mode.
  `Technical` reports the color model, pixel aspect ratio and interlace.
- `CMAP` supplies the stored RGB values as packed `0xRRGGBB` numbers and
  `#rrggbbaa` colors. Transparency is recorded separately. `GRAB` supplies
  a signed hotspot. No missing colors are synthesized.
- `colorCycling` lists CRNG, CCRT and DRNG declarations in file order.
  Divide `ticks` by `timeBase` for seconds per step when timing is present.
  `active` describes the declaration. Playback can additionally filter
  duplicate or out-of-range cycles.
- `scanlinePalettes` lists PCHG, SHAM and CTBL changes by raster line.
  For ANIM, the initial bitmap supplies the display properties. The
  [DPAN declaration](https://wiki.amigaos.net/wiki/ANIM_IFF_CEL_Animations#DPAN)
  is separate from the observed frame count and ANHD timing.
- `nativeComponents` includes frame indices and payload byte ranges.
  `nativeIndex` links to retained chunks. BODY, ABIT and DLTA use byte
  ranges alone. Offsets refer to the inspected file and may change on edit.

Retro details are read-only and excluded from metadata transfers.
Existing decoder information remains in `Hardware` and `DecoderFields`.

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
