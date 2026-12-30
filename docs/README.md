# PicSetGo documentation

[![Go Reference](https://pkg.go.dev/badge/github.com/rabenauge/picsetgo.svg)](https://pkg.go.dev/github.com/rabenauge/picsetgo)
[![CLI guide](https://img.shields.io/badge/CLI-guide-475569)](cli.md)
[![Metadata API](https://img.shields.io/badge/metadata-API-0F766E)](metadata/api.md)
[![WebAssembly guide](https://img.shields.io/badge/WebAssembly-guide-654FF0)](wasm.md)

[Project home](../README.md) · [Format support](formats/README.md) · [Browser converter](https://rabenauge.github.io/picsetgo/)

## Start here

| I want to… | Guide |
| --- | --- |
| Install the CLI or build with selected codecs | [Getting started](getting-started.md) |
| Inspect or convert a file in a terminal | [CLI commands](cli.md) |
| Read an image and write it from Go | [Go API](go.md) |
| Convert files locally in a browser | [Browser walkthrough](browser.md) |
| Embed the converter or call it from JavaScript | [WebAssembly, worker and component](wasm.md) |
| Connect a Go application to a frontend | [Wails and data URLs](go.md#wails-style-usage) |

## Loading and saving

- [Identification and bounded previews](previews.md) covers detection, memory limits, orientation and external palettes.
- [Image collections](collections.md) covers individual pages, frames, layers, icons, previews, gain maps, parts and texture levels.
- [Choosing an output format](saving.md) explains the shared encoder registry and links to the [Go export API](go.md#shared-export-api).
- [Import reports](import-reports.md) identify limitations of the decoded image.
- [Pixel loss reports](pixel-reports.md) compare the exported image with its source.
- [Native export and context APIs](exports.md) cover hardware layouts, explicit conversion profiles and precision-preserving samples.

## Metadata

Start with the [metadata guide](metadata/README.md) or go directly to a task.

| Inspect | Change | Save or share |
| --- | --- | --- |
| [Read source metadata](metadata/reading.md) | [Edit, copy and merge fields](metadata/editing.md) | [Transfer policies](metadata/transfer.md) |
| [Fields and rights](metadata/fields.md) | [ICC profiles and color](metadata/color-management.md) | [Privacy cleanup](metadata/privacy.md) |
| [Texture layout](metadata/textures.md) | [Animation timing](metadata/animation.md) | [Adapter restrictions](metadata/adapters.md) |

For a whole directory, see [JSON sidecars and directory batches](metadata/sidecars.md).

For Go applications see the [metadata registry](metadata/api.md). The [capabilities API](capabilities.md)
reports the features and field operations available in your build.

## Format reference

The [complete format index](formats/README.md) links each registry key to its guide.
Related keys share a guide when they use the same container or hardware layout.

- [JPEG](formats/jpeg.md) · [Ultra HDR](formats/jpeg.md#ultra-hdr) · [JPEG-LS](formats/jpegls.md) · [MPO views](formats/mpo.md) · [Camera RAW previews](formats/camera-raw.md) · [TIFF and BigTIFF pages](formats/tiff.md) · [DCX pages](formats/dcx.md)
- [FITS images and data cubes](formats/fits.md) · [PixInsight XISF](formats/xisf.md) · [SER video frames](formats/ser.md)
- [Scitex CT](formats/scitex.md) · [Pixar Raster](formats/pxr.md) · [Softimage PIC](formats/softimage.md) · [SGI RGB and Sun Raster](formats/workstation.md)
- [Photoshop composites](formats/photoshop.md) · [OpenRaster layers](formats/openraster.md) · [OpenEXR parts](formats/openexr.md)
- [Animation](formats/gif.md) · [Windows icons and cursors](formats/windows-icons.md) · [Apple icons](formats/apple-icons.md)
- [Amiga](formats/retro/amiga.md) · [Atari](formats/retro/atari.md) · [Commodore 64](formats/retro/c64.md) · [MacPaint](formats/retro/macpaint.md) · [ZX Spectrum](formats/retro/zx-spectrum.md)
- [DDS](formats/textures/dds.md) · [KTX2](formats/textures/ktx2.md) · [Basis Universal](formats/textures/basis.md) · [TPL](formats/textures/tpl.md) · [GTX, BFLIM, XTX and TXTR](formats/textures/nintendo.md) · [3DS BCLIM and CTPK](formats/textures/3ds.md) · [BNTX](formats/textures/bntx.md) · [Vita GXT](formats/textures/gxt.md) · [GNF](formats/textures/gnf.md) · [TGA](formats/tga.md)
- [Specifications, codec sources and license notices](references.md)

## Development

[Contributing](development/README.md) · [Adding a decoder](development/adding-decoders.md) ·
[Adding an encoder](development/adding-encoders.md) · [Testing](testing.md) ·
[Roadmap](development/roadmap.md) · [Changelog](../Changelog.md)
