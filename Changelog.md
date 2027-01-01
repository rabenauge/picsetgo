# Changelog

## Unreleased

- Speed up DDS previews and lossless WebP and JPEG 2000 decoding while reducing memory use.

## picsetgo V 0.6.4

- Read and write APNG and animated WebP. Add a [fast lossless WebP mode](docs/formats/webp.md#writing).
- Inspect layers, icons and previews. Edit Ultra HDR JPEG, MPO views, PowerVR v3 blocks and retro palettes.
- Compare metadata, exchange JSON and XMP sidecars and process directories. See the [format matrix](docs/metadata/matrix.md).
- Improve GIF palettes and compression, and preserve straight color during 16-bit AVIF conversion.
- Speed up [decoding, previews and export](docs/verification/2026-12-30-performance.md). Check for regressions and measure peak memory.
- Update `go-openexr` to v1.4.40 to fix PIZ and DWA decoding errors.

## picsetgo V 0.6.3

- Import Wii U GTX and BFLIM, Switch XTX and Retro Studios GameCube/Wii TXTR in Go, the CLI and WebAssembly. Inspect texture metadata, select GTX and XTX textures and open individual GTX, XTX and TXTR mip levels.
- Import PlayStation Vita GXT v3 in Go, the CLI and WebAssembly. Select individual textures and mip levels, expand embedded P4 and P8 palettes and read per-texture metadata.
- Import Nintendo 3DS BCLIM images and CTPK texture packages in Go, the CLI and WebAssembly. Read 14 pixel formats including ETC1 and ETC1A4, select CTPK textures and mip levels and inspect read-only texture metadata.
- Import BigTIFF strips and tiles in either byte order in Go, the CLI and WebAssembly. Select and orient individual pages, inspect their metadata and transfer supported fields during conversion. TIFF export writes classic TIFF.
- Update `github.com/pierrec/lz4/v4` from v4.1.34 to v4.2.0 for XISF decompression.
- Import JPEG-LS grayscale and RGB images at 2–16 bits per channel, including near-lossless scans, and read JPEG-LS comments.
- Import Scitex CT grayscale, RGB and CMYK images and read image titles and technical metadata. Both decoders are available in Go, the CLI and WebAssembly.
- Import Pixar Raster (`.pxr`) in Go, the CLI and WebAssembly. Read 8-bit and 12-bit tiles, run-length packets, alpha, image labels and technical metadata.
- Export one FITS image in Go, the CLI and WebAssembly with selectable integer or floating-point samples. Transfer observation metadata and edit selected fields in uncompressed FITS headers without changing pixel bytes.
- Import PixInsight XISF images and SER astronomy video frames. Inspect image properties, FITS keywords, recording details and frame timestamps.
- Import FITS images and data cubes in Go, the CLI and WebAssembly, including gzip streams and Rice or GZIP tiled images. Select image extensions and planes, inspect observation headers and access the original integer or floating-point samples in Go.
- Require Go 1.27.5 or newer and rebuild the bundled Linux CLI and WebAssembly converter with Go 1.27.5.
- Update the GitHub Actions used for checkout, Go and Node.js setup, and GitHub Pages publishing.
- Export a 2D DDS texture with a DX10 header in Go, the CLI and WebAssembly. Choose RGBA8 or BC1–BC7, generate mipmaps and retain native HDR input with BC6H.
- Export TGA 2.0 truecolor images with optional RLE and straight alpha in Go, the CLI and WebAssembly.
- Import PlayStation 4 GNF v2 textures, including BC1–BC7, cubemap faces and mip levels. Read per-texture metadata and export a single RGBA8 or BC1–BC7 texture with optional mipmaps in Go, the CLI and WebAssembly.
- Export a Nintendo Switch BNTX texture as block-linear RGBA8 with straight alpha and optional mipmaps in Go, the CLI and WebAssembly.
- Import Nintendo Switch BNTX textures in Go, the CLI and WebAssembly. Select textures, array layers, cube faces and mip levels, inspect their metadata and retain BC6H HDR samples.
- Import MPO stereo pairs and other indexed JPEG views. Inspect the MPF record and JPEG metadata of each view.
- Import Ultra HDR JPEGs, read XMP and ISO 21496-1 gain map metadata, and open the gain map as a separate collection entry.
- Import IFF RGB8, RGBN, DEEP and MacPaint. Read their metadata and edit IFF text and pixel aspect ratio without re-encoding the image.
- Import grayscale and RGB PHM images, inspect NetPBM headers and transfer header comments when converting images.
- Import multipage DCX documents and inspect, edit or remove the resolution of individual PCX pages without re-encoding them.
- Compare exported pixels in Go, the CLI and WebAssembly. Optionally require a verified match before saving.
- Apply EXIF orientation to JPEG, MPO, TIFF, PNG and WebP previews and single exports in Go, the CLI and WebAssembly. Each MPO view and TIFF page uses its own orientation.
- Read Atari, Commodore 64 and ZX Spectrum screen metadata, including ST palette registers and C64 load addresses.
- List, inspect and decode individual collection entries in Go, the CLI and WebAssembly.
- Select animation frames, pages, icons, layers, previews, OpenEXR parts and texture mipmaps.
- Edit supported entry metadata without re-encoding pixels and export collections as numbered ZIP archives.
- Exchange IPTC/IIM and XMP creation dates, locations, credits, instructions, subject codes and rights markers.
- Read and edit EXIF digitization times, offsets, subseconds, camera ownership, lens settings and GPS logs.
- Write XMP sublocations on the image and retain support for older nested values.
- Choose metadata policies in the browser and compare fields, ICC profiles and playback before downloading.
- Warn about lost previews and playback changes. Show frame indices for skipped fields.
- Keep precise DPI under `privacy` when PNG density tags agree.
- Preserve compatible ICC profiles. Strict mode fails if a selected profile is lost.
- Query decoder, encoder and metadata support in Go, the CLI and WebAssembly.

## picsetgo V 0.6.2

- Enforce caller limits on padded and floating-point rasters, layered documents, icons and animation frames.
- Decode still previews of animated cursors and IFF images without building the entire animation.
- Recognize AVIF and HEIC budget failures with `errors.Is(err, picsetgo.ErrDecodeLimit)`.
- Preview complete GIF frames with trailing image data and avoid mistaking raw Art Studio and ZX Spectrum screens for incomplete compressed DEGAS images.
- Identify registered images and request bounded still previews from a reader or byte slice.
- Display JPEG previews with EXIF rotation and mirroring using `PreviewOptions.AutoOrient`.
- Reduce large JPEGs, PNGs and saved document canvases with the optional native preview adapter.
- Decode JP2 sYCC and subsampled J2K previews, select raw color explicitly and serialize HTJ2K reconstruction.
- Report missing GVP, Dreamcast PVP and PLT0 companions through a typed error.
- Import embedded TIFF and grayscale EPSI previews from EPS files in Go, the CLI and WebAssembly without executing PostScript.
- Export QOI still images with 8-bit RGB or RGBA in Go, the CLI and the WebAssembly converter.
- View IFF retro metadata with `-metadata` and inspect palette registers and preview color cycles in the WASM demo.
- Inspect IFF display modes, hotspots, color cycling, scanline palettes, DPAN and native graphics components through `Metadata.Retro` and `-metadata-json`.
- Inspect color and HDR metadata and edit ICC profiles in the WASM demo.
- Report HDR sample types, light levels, mastering displays and tone mapping.
- Inspect color declarations and extract, assign or remove ICC profiles without re-encoding pixels.
- Synchronize EXIF, XMP and native comments and mirror PNG license URLs in text and XMP.
- Merge metadata, clear groups and inspect field definitions, sources and conflicts in Go and the CLI.
- Inspect animations and edit frame timing in GIF, IFF ANIM, ANI, APNG and WebP. Change loop counts in GIF, APNG and WebP.
- Inspect metadata across 36 formats in Go and the CLI, including GPU compression, mipmaps, palettes and sampler settings.
- Edit descriptions, custom XMP fields, rights, camera settings and locations without re-encoding pixels. Inspect flash details and RAW sensor dimensions.
- Edit DPI, pixel aspect ratio, gamma, KTX keys and DDS alpha and sRGB settings where supported.
- Copy selected fields or use `-metadata-policy` during conversion. **Copying `all` includes GPS coordinates and serial numbers.**
- Remove personal data, previews, history and comments or strip metadata while keeping copyright notices if desired.
- Export multi-size ICO files and lossless or adjustable-quality WebP stills with transparency in Go, the CLI and the WASM demo.
- Decode ETC1S and UASTC LDR in Basis Universal and KTX2, plus ETC1, ETC2, EAC and ASTC 2D LDR textures, including standalone PKM and ASTC files.
- Read PVRTC2 in PVR v2/v3 and KTX1/KTX2, and export PVRTC2 in KTX2 at 2 or 4 bpp.
- Speed up image decoding and accept ILBM files whose FORM size excludes the final BODY padding byte.
- Add previews, format and metadata display, export settings and GitHub Pages support.

## picsetgo V 0.6.1

- Added package documentation in `doc.go` covering codec registration, image decoding and encoding, and supported formats. Run `go doc .` from the module root to read it.

## picsetgo V 0.6.0

- The Go module is now hosted at `github.com/rabenauge/picsetgo`. Update your import paths when upgrading.
- Building Picsetgo from source now requires Go 1.27.4 or newer.
- Import Blizzard BLP1 and BLP2 textures and choose which stored mipmap to open.
- Open embedded camera RAW previews and choose a smaller stored thumbnail for file previews.
- Import GameCube and Wii BTI textures.
- Open more DDS textures, including DXT2/DXT4, older BC-compressed files,
  grayscale and alpha-only images, and DX10 integer and floating-point textures.
- Import Windows cursors (CUR) with their hotspot coordinates and animated cursors (ANI) with their frame order and timing.
- Import Sony GIM textures.
- Import Sega GVR textures with companion palettes for indexed images.
- Import baseline and progressive JPEG photos (`.jpg` and `.jpeg`).
- Import KTX1 and KTX2 textures, including PVRTC1. The first version also
  supports LATC and ATI/AMD 3Dc textures.
- Import Adobe Photoshop PSD and PSB composites, including ZIP prediction and 32-bit HDR. Read embedded previews and document metadata without decoding the full image.
- Import PNG images with transparency and up to 16 bits per channel.
- Import PVR textures from Sega Dreamcast and Imagination PowerVR, including
  DXT and BC textures in v2 files and HDR textures in v3 files.
- Import SGI RGB images.
- Import Softimage PIC images with color and alpha channels.
- Import Sun Raster images.
- Import standalone Wii TEX0 textures with companion palettes for indexed images.
- Export PlayStation TIM images.
- Import Valve VTF textures from Alien Swarm, Source SDK 2013, Titanfall
  and Strata Source. Version 7.6 supports Deflate and Zstandard compression.
  HDR textures retain their original values when exported to OpenEXR.
- Import Sega XVR textures from Xbox and PC games.

## picsetgo V 0.5.12

- Import binary 16-bit PGM and PPM at full precision, grayscale PAM with
  alpha, and grayscale or RGB PFM. PFM import provides an sRGB preview.
- Check GIF screen size, frame count and total stored frame pixels before
  allocating pixel buffers.
- Speed up Farbfeld decoding by copying the 16-bit RGBA raster directly
  into the output image.
- Decode X11 color names in XPM, including names with spaces, using the
  bundled X.Org color database.
- Speed up QOI decoding by writing RGBA pixels directly into the output buffer.
- Save cropped indexed ILBM in its source display mode and palette.
- Save exact pixel edits with the existing PCHG, SHAM and CTBL scanline palettes.
- Save exact RGB edits to fixed-palette HAM6 and HAM8 stills in their native
  mode. Report the coordinates of edits outside the source HAM representation.
- Read and write IFF picture titles, authors and copyright notices.
- Save 8-bit IFF PBM images as ILBM with their original dimensions, palette
  registers, pixel indices and transparency.
- Resave complete HAM6 and HAM8 animations with their native commands, palettes,
  frame timing and deltas.
- Preserve the source display mode, planes and palette when exporting an
  ACBM or the first ANIM frame as ILBM, including AGA and HAM sources.
- Read and write GRAB brush hotspots in IFF bitmap metadata.
- Resave Extra Half-Brite ILBM with its six bitplanes, palette and half-bright
  pixel indices. Resave 24-bit ILBM as direct RGB automatically.
- Keep the source mode, bitplane count, palette and geometry when resaving
  standard indexed ILBM, including AGA images with 256 RGB registers.
- Save unchanged HAM6 and HAM8 stills as native ILBM, preserving their pixel
  commands, base palette and display mode.
- Preserve bitmap pixel aspect and ANNO comments when exporting ANIM.
- Decode SHAM and CTBL scanline palettes, including interlaced images, and
  retain the palette chunks on native ILBM export.
- Round cumulative ANIM timing when converting 60 Hz ticks to GIF delays.
- Expose IFF pixel aspect and ANNO comments in image metadata and preserve them
  on default ILBM export.
- Render and retain scanline palette changes from uncompressed and Huffman-coded
  PCHG chunks in indexed, Extra Half-Brite and HAM bitmaps.
- Update EHB half-bright colors on each palette change and render HAM6/HAM8
  cycles with the original hold-and-modify commands.
- Play Deluxe Paint IV DRNG cycles with nonadjacent registers and RGB colors.
- Read Graphicraft CCRT palette cycles, including their direction and interval.
- Export indexed IFF ANIM animations with ANIM-5 deltas and full replacement
  frames through the Go API and CLI.
- Preserve CRNG, CCRT and DRNG chunks, palette register order and pixel indices when saving
  decoded indexed IFF images as ILBM.
- Honor each CRNG palette range's rate when rendering IFF color cycling.
- Preserve mask-plane and transparent-index transparency in IFF color-cycle
  animations and their GIF exports.
- Decode ANIM-5 XOR deltas and ANIM-7/ANIM-8 short and long vertical deltas,
  including for animated GIF export.
- Export 24-bit RGB ILBM with optional ByteRun1 compression and binary
  transparency. Select `Planes: 24` in Go or `-ilbm-24bit` on the CLI.

## picsetgo V 0.5.11

- Import and export Radiance HDR RGBE and XYZE through the Go API, CLI and
  WebAssembly. The decoder retains native HDR samples, handles all eight
  orientations and reads flat, legacy RLE and component-RLE scanlines.
- Import uncompressed monochrome Wireless Bitmap Type 0 still images
  (`.wbmp`) through the Go API, CLI and WebAssembly.
- Import X11 Window Dumps (`.xwd`, version 7) through the Go API, CLI
  and WebAssembly, including packed and planar pixels, indexed colors,
  and TrueColor and DirectColor visuals.
- Add primary-image metadata readers and optional caller decode limits for AVIF
  and HEIC, keeping the standard gav1d/libheif backends and existing entry points.
- Separate metadata and raster allowances; validate coded geometry and forward
  AVIF frame caps to gav1d before raster allocation.

## picsetgo V 0.5.10.1

- Add warnings
- Require an explicit CLI output path when the inferred name refers to the input file.
- Preserve linear BT.709 brightness on KTX2 re-export, use the descriptor's sRGB
  information, include edge texels in odd-sized mipmaps and apply the decoded
  byte limit to the selected level.
- Preserve native DDS and KTX2 BC6H samples when exporting OpenEXR.
- Preserve 16-bit palette colors in OpenRaster layers and merged canvases, and
  apply non-isolated group opacity to each child during canvas reconstruction.
- Read XBM files with C header guards, unrelated macros and integer suffixes.

## 0.5.10

- Import KTX2 (`.ktx2`) 2D textures with BC1–BC7, uncompressed pixels,
  Zstandard or zlib, and selectable mip levels. Export RGBA8 KTX2 textures
  with alpha and optional mipmaps through the Go API and CLI.
- Import and export X BitMap (`.xbm`) and Apple Icon Image (`.icns`) through the
  shared Go API, CLI and WebAssembly.
- Export JPEG (`.jpg`, `.jpeg`), TIFF (`.tif`, `.tiff`), BMP (`.bmp`) and
  OpenEXR (`.exr`) through the shared Go API, CLI and WebAssembly.
- Accept PNG input in the CLI when exporting lossless JPEG 2000 (`.jp2`, `.j2k`).
- Export Farbfeld (`.ff`) with lossless 16-bit RGBA and straight alpha.
- Import and export GameCube/Wii TPL textures in Pure Go, including all eleven
  GX pixel formats, palettes, multiple textures and mipmaps.
- Import and export OpenRaster (`.ora`) documents in Pure Go, with editable
  raster layers and groups, transparent 8- and 16-bit PNG data and a saved canvas.
- Import and export AmigaOS 4 ARGB Workbench icons (`.info`) with alpha and
  optional selected states. Also import PNG-based Workbench icons.
- Add optional format selection for Makefile CLI and WASM builds and list the
  supported package names in `make help`.
- Fix ILBM decoding for annotated ByteRun1 images with byte-aligned bitplane
  rows and for images stored inside a single nested ILBM FORM.

## 0.5.9

- Read first-page TIFF data directly from seekable files and retain buffered decoding for legacy directory repairs.
- Decode ByteRun1-compressed ILBM still images using one reusable bitplane row.
- Convert 24-bit ILBM in eight-pixel groups, reuse ANIM-5 bitplane buffers, and reduce intermediate storage for PBM and ACBM.
- Read the saved Krita canvas directly from seekable archives.
- Decode PCX directly into the output image with at most one intermediate raster row.
- Stream DDS decoding in bounded chunks and seek directly to the selected mipmap in files.
- Add DDS BC4, BC5, BC6H and BC7 decoding and selection of individual mipmaps.
- Add Sixel export and a scaled terminal preview using `-preview`.
- Add Krita (`.kra`) import using the document's saved canvas image.
- Add JPEG XL still image import using gojxl, with lossless and lossy
  decoding, orientation, native 16-bit integer output and associated alpha.
- Add Pure Go JPEG XR / HD Photo import for `.jxr`, `.wdp` and `.hdp`,
  including 1/8/16-bit integer samples, CMYK8, HALF/FLOAT HDR, alpha, tiling and both codestream layouts.
- Store SIXEL repeats as spans and read Amiga IFF bitmap chunks directly from the input buffer. 
- Speed up uncompressed Atari ST DEGAS and C64 Koala decoding.
- Limit encoded input to 512 MiB for byte slices, streams, files and
  format-specific readers, including files opened by the CLI
- Build the bundled Linux CLI and WebAssembly converter with Go 1.27.4
- Add a static browser converter with binary Web Worker transfers, format selection,
  metadata, previews and downloads
- Reuse scratch buffers for native C64 and Atari ST exports and reduce allocations
  when decoding compressed DEGAS images

## 0.5.8

- Add pure-Go JPEG 2000 import and lossless export for JP2 (`.jp2`) and raw J2K
  (`.j2k`) in the CLI and Go API, with transparency and up to 16 bits per channel
- Add OpenJPEG reference images for RGBA and 16-bit grayscale under `testimgs/jpeg2000`
- Add pure-Go OpenEXR import with HDR samples and SDR preview
- Add AVIF with gav1d
- Group standalone test images by format and add a reference-corpus index
- Rename the IFF package from `formats/ilbm` to `formats/iff` for ILBM/PBM/ACBM/ANIM

## 0.5.7.1

- Prefer NetPBM signatures over TGA and other heuristic format matches

## 0.5.7

- Share fixture loading and native writer checks; make CLI execution directly testable
- Rename the CLI package to `cmd/picsetgo`
- Update DDS CLI tests for structured metadata output
- Add C64 Doodle/Art Studio import, Doodle/Koala/Art Studio export and RAW APIs
- Add Amiga indexed ILBM/RAW export and conversion for OCS/ECS/AGA display modes
- Add Atari ST/STE DEGAS, compressed DEGAS, NEOchrome and RAW APIs
- Add Atari 8-bit and ZX Spectrum native codecs, analysis and conversion
- Add NetPBM/PFM decoding, conversion and export with native sample precision
- Fix native palette, display-mode, validation and cancellation handling
- Expand native format tests with reference files under testimgs
- Improve metadata inspection and extensible image export
- Add CLI options to list export formats and choose still or animated output
- Decode classic TIFF files with unsorted first-directory tags or a missing
  byte count for a single uncompressed strip when its raster size is unambiguous

## 0.5.6

- Add independent GIF animation fixtures and bounded Sixel decoder fuzzing
- Preserve GIF disposal, loop count and global background during GIF export
- Add Amiga NewIcon and GlowIcon decoding
- Add DDS DXT3/BC2, DXT5/BC3 and DX10 BC1/BC2/BC3 support
- Add CLI `-info-json` and display decode warnings on stderr
- Fix Amiga icon metadata and palette inheritance; expand real-file regression tests

## 0.5.5

- Make `*picsetgo.Image` implement Go's `image.Image` interface directly,
  preserving bounds, palettes, transparency and channel precision
- Add `picsetgo.DecodeReader` and explicit `Decode(io.Reader)` entry points
  for every format package
- Add opt-in `formats/stdimage` registration for signature-based formats with
  `image.Decode` and `image.DecodeConfig`, including configuration inspection
  without pixel decoding and bounded IFF/PAM metadata handling
- Preserve the existing Picsetgo API, metadata, animation frames and warnings;
  retain GIF, TIFF and WebP adapters without competing Go decoder registrations
- Add compatibility, configuration, reader-error and registration-isolation
  tests and document standard-library usage

## 0.5.4

- Preserve exact colors and transparency in GIF animation frames when they fit
  a 256-entry palette; retain transparency when color quantization is needed
- Prevent pixel trails when exporting decoded IFF ANIM snapshots to animated GIF
- Add HEIC and AVIF primary-image decoding through optional cgo/libheif builds
  (`-tags libheif`), including alpha and container transformations
- Register HEIC/AVIF signatures and metadata; explain native setup in builds
  without libheif instead of misidentifying input as raw retro image data
- Add native pixel, transparency, rotation, malformed-input, size-limit,
  concurrency and CLI tests with small lossless fixtures

## 0.5.3

- Add PlayStation 2 TIM2 revision 4 decoding, indexed/direct color, CSM1/CSM2
- Add PlayStation TIM decoding (4/8-bit indexed, 16/24-bit direct color),
  compatibility handling for reserved flags, and tests for all eight TIM samples
- Add tests
- Fix IFF ANIM-parser

## 0.5.2

- Add TIFF decoding through golang.org/x/image/tiff
- Reject out-of-range Sixel RGB percentages before color conversion
- Fix Amiga icon plane mapping and image scanning after unusable pointers
- Enforce image size limits for expanded Amiga icon canvases
- Fix 32-bit pointer overflow in the Amiga icon decoder
- Fix inconsistent fallback for malformed XPM hex colors
- Fix false VGA-palette detection in RGB PCX files
- Reject malformed NetPBM header numbers and expand TGA RLE, orientation, palette
- Fix DDS row padding
- Add DDS/WebP decoding, export
- Add tests
- Fix Farbfeld decoder

## 0.5.1

- Added ICO decoding and expanded BMP/ICO support for bitfields, RLE4/RLE8, COREHEADER, and transparency.
- Fixed edge cases in QOI, NetPBM, and TGA decoding.
- Expanded tests for decoders, exports, CLI, and Wails.
