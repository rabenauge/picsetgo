# Changelog

## Unreleased

- Query registered metadata adapters, supported operations and field limits with `Registry.Formats`, `Registry.Capabilities` and `-metadata-capabilities`.
- Read and edit camera, lens, exposure, time, GPS, resolution, orientation, color space and rights fields without re-encoding pixels. Expose typed sections in metadata JSON and additional read-only Camera RAW fields.

- Remove GPS, serial numbers, personal details, previews, history and comments without re-encoding images. Add `-strip-metadata`, `-keep-copyright`, `Registry.Sanitize` and `Registry.SanitizeFile` with staged file replacement.
- Select metadata during image conversion with `-metadata-policy`, `-metadata-fields` and `-metadata-strict` or the Go APIs `Registry.PlanConversion` and `decoded.EncodeBytes`.
- Read, edit and convert pixel aspect ratios in IFF and PNG, including absolute pixel density in PNG.
- Detect metadata formats by content with `metadata/all`, edit files via staged replacement and plan transfers of shared descriptive fields.
- Inspect, edit and copy metadata from the CLI with `-metadata`, `-metadata-json`, `-set-metadata`, `-add-metadata`, `-remove-metadata` and `-copy-metadata`.
- Support ILBM files whose FORM size excludes the final BODY padding byte.
- Edit descriptive metadata in IFF, PNG, JPEG, WebP, TIFF, PSD/PSB, TGA, GIF and OpenEXR without re-encoding pixels.
- Read and edit Radiance HDR comments in RGBE and XYZE images without re-encoding pixels.
- Read Camera RAW capture metadata and embedded preview information without decoding pixels.
- Read and edit native KTX1 and KTX2 keys while preserving stored texture and mipmap data.
- Edit DDS alpha declarations and matching DX10 sRGB formats without changing stored texture data, mipmaps, arrays or cube faces.
- Inspect DDS texture formats, mipmaps, arrays and cubemap faces from legacy and DX10 headers.
- Read and edit descriptive EXIF and XMP in AVIF and HEIC/HEIF still images while preserving encoded image items.
- Read JPEG XL EXIF, XMP and ICC profiles and edit descriptive fields without changing the image codestream.
- Read JP2 ICC profiles and native metadata, edit JP2 EXIF and XMP without changing codestreams, and inspect raw J2K headers.
- Read JPEG XR metadata and edit per-image XMP and native descriptive fields without changing the image or alpha codestreams.
- Export multi-size Windows icons (`.ico`) with transparency, the CLI and the WASM demo.
- Export lossless or adjustable-quality WebP still images with transparency in Go, the CLI and the WASM demo.
- Decode ETC1S and UASTC LDR textures in Basis Universal and KTX2 files.
- Decode ETC1, ETC2, EAC and ASTC 2D LDR textures, including standalone PKM and ASTC files.
- Read PVRTC2 textures in PVR v2/v3, KTX1 and KTX2, and export KTX2 at 2 or 4 bpp.
- Speed up decoding for images
- Add previews, format and metadata display, export settings and GitHub Pages support to the WASM demo.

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
