# Roadmap

[Documentation](../README.md) · [Development](README.md)

The next release is **0.6.4**. Its focus is animation export, metadata
workflows and measurable performance improvements. See the
[changelog](../../Changelog.md) and [AVIF and JPEG XL checks](../verification/2026-12-30-export-codecs.md).

## Metadata

These are open tasks beyond the current [metadata API](../metadata/api.md).
They have no assigned release dates. The [adapter reference](../metadata/adapters.md)
describes current support.

### Embedded previews

- [ ] Extend `Metadata.Previews` beyond Camera RAW. List embedded thumbnails,
  previews, mipmaps and icons consistently across supported containers.
- [ ] Report the kind of each preview and distinguish verified previews
  from entries known only from their headers. Proposed fields are
  `PreviewType` and `PreviewValid`.
- [ ] Provide a common way to select an embedded image by type and size.
  Build on [collection entries](../collections.md) and
  [bounded decoding](../previews.md).

### Documents and layers

- [ ] Add a shared `Metadata.Document` group for PSD/PSB, Krita, OpenRaster,
  TIFF/BigTIFF and OpenEXR where applicable. Proposed fields include
  `DocumentWidth`, `DocumentHeight`, `DocumentResolution`, `HasComposite`
  and `HasThumbnail`.
- [ ] Expose `PageNames` alongside the existing page index and count.
- [ ] Report layer structure through `LayerCount`, `LayerNames` and
  `LayerGroups`. Include `LayerVisibility`, `LayerOpacity` and
  `LayerBlendMode`. Keep inspection independent of layer editing.

### Metadata writers

For each writer, preserve the encoded image data and unrelated metadata.
Only offer edits when the format defines a suitable representation.
The original plan gave Ultra HDR JPEG first priority, Camera RAW and raw
J2K second priority, and texture and retro formats third priority. MPO
had no assigned priority.

| Container | Open work |
| --- | --- |
| [Ultra HDR JPEG](../formats/jpeg.md#ultra-hdr) | Enable edits and privacy cleanup while preserving the auxiliary image, gain map declarations and offsets. |
| [MPO](../formats/mpo.md) | Edit individual JPEG views and keep the MPF index and dependencies valid. |
| [Camera RAW](../formats/camera-raw.md) | Investigate safe edits without disturbing sensor data, previews or maker notes. |
| [JPEG 2000](../formats/jpeg2000.md) | Determine which metadata can be written to raw J2K codestreams. JP2 already supports edits. |
| [GPU textures](../metadata/textures.md) | Write PowerVR v3 metadata blocks and investigate native fields in Valve VTF and other read-only texture adapters. |

- [ ] Evaluate XMP sidecar files for workflows that keep originals unchanged.
  The current [JSON sidecars](../metadata/sidecars.md) store normalized fields.
  Avoid proprietary metadata extensions in formats such as QOI.

### Retro graphics and IFF

- [ ] Add a standalone metadata adapter for Amiga Workbench icons. Check
  which native fields can be edited in addition to reading the icon data.
- [ ] Extend the [IFF adapter](../metadata/reading.md#iff-metadata) to RGFX
  and IMAG. Handle Maya IFF separately.
- [ ] Support writing `TEXT` chunks only for FORM types that define their meaning.
- [ ] Validate native component changes separately from descriptive text.
  Assess palette and color register edits for Atari DEGAS, NEOchrome,
  Atari 8-bit Graphics 0, C64 Art Studio, Doodle, Koala and ZX Spectrum SCR
  according to the data each format actually stores.

### Interoperability

- [ ] Extend the [RAW reference tests](../testing.md#camera-raw-preview-import)
  and [JPEG comparisons with Exiv2](../testing.md#metadata-field-coverage)
  to more formats. Compare reads and rewrites with ExifTool and other
  independent tools, including checks for unchanged pixel payloads.

## Planned input format support

- SVG (`.svg`)
- Macintosh PICT (`.pict`, `.pct`)
- Additional IFF formats

## Planned features

- Support more output formats.
- Preserve the display aspect ratio of non-square pixels in C64 Multicolor
  and Amiga PAL modes.
- Scale pixel art by 2×, 4× or 8× using nearest-neighbor sampling.
- Let CLI and Wails users choose the interpolation method for previews.
