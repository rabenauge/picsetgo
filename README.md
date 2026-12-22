# picsetgo V 0.6.2

**Read the past. Preserve the present. Convert for the future.**

Author: Bodo Hinüber, Thomas Titus Grothaus

[Changelog](Changelog.md)

`picsetgo` is a small Go graphics conversion library (non-)mainstream formats.
It detects supported image data through a decoder registry and exports decoded
images as normal Go `image.Image` values, PNG bytes, or browser-friendly PNG
data URLs.
Successful decodes can carry non-fatal compatibility notes in
`picsetgo.Image.Warnings`, for example when a decoder accepts a non-standard
file by ignoring trailing image data.

Projects that use `picsetgo` include the [Mischmasch](https://mischmasch.app/)
file manager and PixelEdith, a pixel art tool.

## Features

- Generic decoder registry
- [Image collections](#image-collections) with lazy entry selection, metadata and ZIP export
- Usable from normal Go programs
- Wails
- [Embeddable browser converter](#browser-converter) powered by WebAssembly
- Shared writer-based export API with encoder registration, format capabilities
  and explicit animation selection
- PNG data URL export for Wails/frontend usage
- Clear diagnostics when a recognized input is corrupt, non-standard, or an unsupported variant


## Browser converter

[Open the browser converter on GitHub Pages](https://rabenauge.github.io/picsetgo/).
See the [WebAssembly guide](docs/wasm.md) for complete HTML examples, the
worker protocol, the JavaScript API and builds with selected formats.

Copy `picsetgo-converter.js`, `picsetgo-converter.css`, `picsetgo-worker.js`,
`wasm_exec.js` and `picsetgo.wasm` from [the static example](docs/wasm-example/)
into one directory on your site. Embed the converter wherever the controls should appear:

```html
<script type="module" src="./picsetgo/picsetgo-converter.js"></script>
<picsetgo-converter></picsetgo-converter>
```

Serve the files over HTTP or HTTPS. The component loads its assets from the
module directory. Serving the binary as `application/wasm` enables streaming
compilation. A Web Worker opens the image once, shows its detected format,
dimensions, metadata and warnings, and keeps the original available for multiple
downloads. All files stay in the browser. The source preview remains visible
while you change the output format.

Choose a [metadata policy](docs/wasm.md#metadata-transfer) and click
**Review export**. **Preserve** is the browser component's default. It
includes compatible ICC profiles and can carry GPS coordinates and camera
serial numbers. Choose **Privacy** for a smaller selection or **Choose
fields** to select individual tags. Compare the original with the encoded
file, check warnings and click **Download**. Changing the settings clears
the previous download.

For IFF images, expand **Retro graphics** to inspect display settings and
the stored palette. Select a register with the mouse or arrow keys to see
its RGB value. **Home** and **End** jump to the first and last swatches.
Use **Play** or **Step** to preview one active CRNG, CCRT or DRNG cycle at
a time. **Reset palette** restores the stored colors. Only the swatches
change during playback. The image and downloads stay unchanged. The panel
shows up to 256 registers and the first 64 cycle declarations.

Expand **Color & HDR** for source color coordinates, transfer function,
sample type and available HDR light levels. The preview's tone mapping is
listed separately. Under **ICC profile** you can download an embedded
profile or choose an ICC/ICM file up to 16 MiB. Supported formats also
offer removal. Profile edits download a copy in the source format without
re-encoding pixels. Reopen that copy to inspect it. Each operation starts
from the selected input, including **Save as** conversions.

The initial output is PNG for still images and GIF for animations. Choose
WebP compression and quality, JPEG quality, PNG compression, KTX2 texture compression or PlayStation TIM color depth under **Save as**. The
format menu lists the registered encoders, including JP2 and J2K. Native
retro formats have the same palette and dimension requirements as the CLI.
The browser also opens PSD and PSB composites, including HDR documents.
Select a
texture and its companion palette together when importing indexed TEX0,
external-palette GVR or indexed Dreamcast PVR. The selection can total up to 64 MiB. HEIC metadata
and ICC operations work in the browser. HEIC previews and conversion
require the optional native libheif build.

Run `make wasm` from the repository root to assemble the browser bundle in
`build/wasm/`. Run `make serve` to build and serve it at `http://127.0.0.1:8080`.
Use `make serve PORT=8081` to choose a different port.

To publish from a GitHub repository, select **Settings → Pages → Build and deployment
→ Source → GitHub Actions**. The **Publish browser converter** workflow deploys
the checked-in example when it changes on `main` and can also be run manually.
After changing the Go bridge or codecs, run `./docs/wasm-example/build.sh`
to refresh the shipped WebAssembly bundle.

## Supported input formats

- Atari 8-bit Graphics 0 character screen dumps (`.gr0`, `.asc`, and 960/1024-byte `.scr`)
- Atari ST DEGAS `.pi1/.pi2/.pi3` and compressed DEGAS Elite `.pc1/.pc2/.pc3` decoder
- Atari ST NEOchrome `.neo` decoder
- BMP decoder for indexed/direct-color Windows bitmaps, bitfields, and RLE4/RLE8 (.bmp)
- Farbfeld decoder preserving full 16-bit RGBA channels, including PNG export
- GEM .IMG decoder for 16-color Atari ST/PC images
- GIF / animated GIF decoder (.gif)
- PNG images (`.png`), including indexed color, grayscale, truecolor, transparency and 16-bit channels. Interlaced images are supported. For animated PNGs, the importer reads the default still image.
- HEIC/HEIF primary-image decoder (`.heic`, `.heif`), using libheif (optional native build)
- AVIF primary-image decoder and still-image encoder (`.avif`), using [gav1d](https://github.com/gen2brain/gav1d) (pure Go)
- JPEG photographs (`.jpg`, `.jpeg`), including baseline and progressive 8-bit images in grayscale or color.
- [JPEG 2000](#jpeg-2000) still images in JP2 containers (`.jp2`) and raw codestreams (`.j2k`, `.j2c`, `.jpc`)
- [JPEG XL](#jpeg-xl-import) still image import (`.jxl`), including lossless and lossy coding, alpha and 16-bit output
- [JPEG XR](#jpeg-xr-import) / HD Photo import (`.jxr`, `.wdp`, `.hdp`) with native integer and HDR samples
- [Camera RAW Preview Import](#camera-raw-preview-import) for embedded, camera-rendered images and thumbnails
- [Encapsulated PostScript](#eps-preview-import) embedded TIFF and EPSI previews (`.eps`, `.epsf`, `.epsi`)
- [Adobe Photoshop](#photoshop-import) saved composite images (`.psd`, `.psb`)
- [Krita](#krita-import) saved canvas import (`.kra`)
- [OpenRaster](#openraster-import-and-export) layered image import (`.ora`)
- OpenEXR HDR import (`.exr`), using [go-openexr](https://github.com/mrjoshuak/go-openexr) (pure Go), with native HALF/FLOAT samples and an SDR preview
- [Radiance HDR](#radiance-hdr-import-and-export) RGBE and XYZE import (`.hdr`, `.pic`, `.rgbe`, `.xyze`), with native HDR samples and an SDR preview
- [Softimage PIC](#softimage-pic-import) images (`.pic`), including 16-bit channels and transparency
- Windows icon decoder for PNG and DIB images, including bitfields and RLE (`.ico`)
- [Windows CUR and ANI](#windows-cursor-import) static and animated cursors, including hotspots and animation timing
- [Apple Icon Image](#xbm-and-apple-icons) (`.icns`)
- IFF/ILBM decoder for paletted 1..8 bitplane images
- IFF/ILBM decoder for 24-bit planar RGB images
- IFF/ACBM decoder for Amiga contiguous bitplane images
- IFF/ILBM HAM6/HAM8 and EHB display modes
- IFF/ANIM decoder for ANIM-5, ANIM-7 and ANIM-8 animations
- IFF/PBM decoder for 8-bit chunky paletted images
- IFF/ILBM uncompressed BODY, ByteRun1, and Atari ST VDAT compression
- [Amiga Workbench icons](#amiga-workbench-icons) (`.info`) in classic, NewIcon, GlowIcon, OS4 ARGB and PNG variants
- C64 HiRes / Art Studio bitmap decoder
- C64 Doodle HiRes bitmap decoder (`.dd`, 9218-byte files with load address `$5c00`)
- KoalaPainter / `.koa` decoder for C64 multicolor bitmap images
- PCX decoder for 1-bit monochrome, packed 2/4-bit indexed, planar EGA/CGA,
  8-bit indexed, and 24-bit RGB images
- PlayStation TIM decoder for 4/8-bit indexed and 16/24-bit direct-color images (`.tim`)
- PlayStation 2 TIM2 decoder for 4/8-bit indexed and 16/24/32-bit direct-color images (`.tm2`, `.tim2`)
- [Sony GIM and Dreamcast/PowerVR PVR](#gim-and-pvr-import) textures (`.gim`, `.pvr`)
- [SGI RGB and Sun Raster](#sgi-rgb-and-sun-raster-import) workstation images, including run-length compression (`.sgi`, `.rgb`, `.rgba`, `.bw`, `.ras`, `.sun`, `.sunras`)
- Standalone [GameCube/Wii BTI](#ktx1-vtf-and-bti-import) textures in all eleven GX pixel formats, including indexed palettes and CMPR (`.bti`)
- [GameCube/Wii TPL](#tpl-import-and-export) textures with palettes and mipmaps (`.tpl`)
- [Wii TEX0, Sega GVR and Sega XVR](#tex0-gvr-and-xvr-import) standalone textures (`.tex0`, `.gvr`, `.xvr`)
- [Blizzard BLP1 and BLP2](#blp-import) textures with selectable mipmaps (`.blp`)
- Basis Universal ETC1S and UASTC LDR 4×4 textures with mipmaps (`.basis`, `.ktx2`)
- Standalone ASTC 2D LDR textures (`.astc`) and PKM 1.0/2.0 ETC/EAC textures (`.pkm`)
- [Khronos KTX1](#ktx1-vtf-and-bti-import) 2D textures with 8-bit channels, packed 16-bit pixels, BC1–BC7, PVRTC1/2, ETC1/2, EAC or ASTC 2D LDR compression (`.ktx`)
- [Valve VTF](#ktx1-vtf-and-bti-import) 7.0–7.6 PC textures, including DXT, ATI1N/ATI2N and Titanfall or Strata Source BC formats (`.vtf`)
- [Khronos KTX2](#ktx2-import-and-export) 2D textures with BC1–BC7, PVRTC1/2, ETC2, EAC, ASTC 2D LDR, uncompressed pixels and mipmaps (`.ktx2`)
- TGA/TARGA decoder for color-mapped, truecolor, and grayscale images
- NetPBM decoder for PBM, PGM, PPM, PAM and PFM, including binary 16-bit PGM/PPM and grayscale PAM with alpha
- QOI decoder and [encoder](#qoi-export) for Quite OK Image RGB/RGBA images
- Sixel decoder for DEC terminal sixel graphics
- TIFF decoder for `.tif`/`.tiff` images, by [`golang.org/x/image/tiff`](https://pkg.go.dev/golang.org/x/image/tiff), preserving 8/16-bit channels and alpha
- Wireless Bitmap import for uncompressed monochrome Type 0 still images (`.wbmp`)
- WebP decoder for static images (`.webp`), by [`golang.org/x/image/webp`](https://pkg.go.dev/golang.org/x/image/webp)
- [X BitMap](#xbm-and-apple-icons) monochrome X11 and X10 images (`.xbm`)
- XPM (X PixMap) text-based images with X11 color names (.xpm)
- X11 Window Dump import (`.xwd`, version 7) for bitmap, planar and packed pixmap data
- [DDS](#dds-import) textures with BC1–BC7, DX10 color formats, legacy RGB, luminance, alpha and selectable mipmaps (`.dds`)
- ZX Spectrum `.scr` screen dump decoder

## Supported export formats

The CLI and [shared export API](#shared-export-api) support:

- PNG (`.png`), including 16-bit channels and transparency
- [JPEG](#jpeg-tiff-and-bmp-export) (`.jpg`, `.jpeg`) with adjustable quality
- [WebP](#webp-export) (`.webp`) lossless or lossy still images with transparency
- [TIFF](#jpeg-tiff-and-bmp-export) (`.tif`, `.tiff`), with lossless compression and 16-bit channels
- [BMP](#jpeg-tiff-and-bmp-export) (`.bmp`) uncompressed Windows bitmaps
- [OpenEXR](#openexr-export) (`.exr`) scanline HDR images with 32-bit float samples
- [Radiance HDR](#radiance-hdr-import-and-export) RGBE (`.hdr`, `.pic`, `.rgbe`) and XYZE (`.xyze`) images
- [Farbfeld](#farbfeld-export) (`.ff`), with lossless 16-bit RGBA
- [QOI](#qoi-export) (`.qoi`), with lossless 8-bit RGB or RGBA
- GIF and animated GIF (`.gif`)
- [Sixel](#terminal-preview) still images (`.six`, `.sixel`)
- [AVIF](#avif-export) still images (`.avif`), using [gav1d](https://github.com/gen2brain/gav1d) (pure Go)
- [JPEG 2000](#jpeg-2000) lossless still images (`.jp2`, `.j2k`)
- [C64 Doodle](#c64-doodle-export) HiRes bitmaps (`.dd`)
- [C64 Koala Painter](#c64-koala-export) multicolor bitmaps (`.koa`, `.kla`)
- [C64 Art Studio](#c64-art-studio-export) HiRes bitmaps (`.art`)
- [Amiga IFF/ILBM](#amiga-ilbm-export) indexed and 24-bit RGB images (`.iff`, `.ilbm`, `.lbm`), with optional ByteRun1 compression
- [Amiga IFF ANIM](#amiga-anim-export) indexed animations (`.anim`)
- [AmigaOS 4 ARGB Workbench icons](#amiga-workbench-icons) (`.info`) with transparency
- [Apple Icon Image](#xbm-and-apple-icons) (`.icns`) with standard and Retina sizes and transparency
- [Windows icons](#windows-ico-support-and-limitations) (`.ico`) with seven sizes and transparency
- [X BitMap](#xbm-and-apple-icons) monochrome X11 images (`.xbm`)
- [OpenRaster](#openraster-import-and-export) editable raster-layer documents (`.ora`)
- [PlayStation TIM](#playstation-tim-import-and-export) with 4/8-bit indexed and 16/24-bit direct color (`.tim`)
- [GameCube/Wii TPL](#tpl-import-and-export) textures in all eleven GX pixel formats (`.tpl`)
- [Khronos KTX2](#ktx2-import-and-export) 2D textures with RGBA8 or PVRTC2 compression and optional mipmaps (`.ktx2`)

PNG and GIF are registered automatically. Import `formats/all` or the individual
format packages to register the other encoders. Run `picsetgo -export-formats-json`
to list registered exports and their capabilities.

Additional native Go APIs write [Atari ST/STE DEGAS and NEOchrome](#native-atari-stste-degas-export),
Atari 8-bit formats, ZX Spectrum SCR, NetPBM/PFM samples and C64/Amiga/Atari RAW
graphics. See [native export and context APIs](docs/exports.md) for their
formats, constraints and usage; these use explicit package APIs rather than
the shared export registry.

## Roadmap

Planned input format support:

-  SVG (`.svg`)
-  Macintosh PICT (`.pict`, `.pct`)
-  more IFF formats
-  much more ;)

Planned features:

-  more target formats
-  Extend [retro metadata inspection](#retro-graphics) beyond Amiga IFF to cover other platforms, including Atari hardware registers.
-  Extend EXIF orientation beyond JPEG previews to TIFF and import/export workflows.
-  Retro Aspect Ratio Preservation: Non-square pixel correction (e.g., C64 Multicolor 2:1 or Amiga PAL modes).
-  Integer Pixel-Art Scaling: Sharp Nearest-Neighbor upscaling (2x, 4x, 8x) without color bleeding.
-  Selectable Interpolation for Previews: Fast, optimized scaling for sharp previews in CLI or Wails.

## Install / use locally

From the repository root, use Go 1.27.4 or newer. Choose an input file for one
of the examples below; the decoder detects the format from the file contents.
Run `-formats-json` for the complete list of registered formats and extensions.

`make` builds the CLI as `build/picsetgo`. `make test` runs the Go test suite,
and `make clean` removes the generated CLI and browser bundle files.
`make install` installs the CLI to `/usr/local/bin` by default. Set `PREFIX`
to change the installation prefix, or `DESTDIR` to stage a package.
For a system-wide install with `sudo`, run `make build` as your regular user,
then run `sudo make install` to copy the built executable.

`make help` lists the optional format packages. Set `FORMATS` to a
comma-separated list to select packages for the CLI or browser build.

```sh
make build FORMATS=iff,neochrome
make wasm FORMATS=iff
make serve FORMATS=iff
```

`iff` includes ILBM, PBM, ACBM and ANIM. The `basis`, `blp`, `dds`, `ktx2` and
`tpl` packages support `-mip-level`. Select
`sixel` for `-preview`, `png` for PNG import, and `jpeg` for JPEG import and export in a selective build. PNG and GIF are built-in outputs. The browser also
accepts PNG and JPEG as built-in inputs.

Selected builds are stored under `build/formats/` in the format order shown by
`make help`. The first example builds `build/formats/iff,neochrome/picsetgo`.
Pass the same `FORMATS` selection to `make install` or `make clean`. Omitting
`FORMATS` selects the full build in `build/`.

```bash
go test ./...
go build -o picsetgo ./cmd/picsetgo
./picsetgo -o icon.png input.ico
./picsetgo -o picture.tiff input.png
./picsetgo -o photo.png photo.jpg
go run ./cmd/picsetgo -o output.png input.iff
go run ./cmd/picsetgo -o output.png input.lbm
go run ./cmd/picsetgo -o output.png input.pbm
go run ./cmd/picsetgo -o output.png input.qoi
go run ./cmd/picsetgo -o output.png  ...
...
go run ./cmd/picsetgo -format gif -o output.gif input.iff
go run ./cmd/picsetgo -o animation.gif input.anim
go run ./cmd/picsetgo -info input.ico
go run ./cmd/picsetgo -info-json input.dds
go run ./cmd/picsetgo -formats-json
go run ./cmd/picsetgo -o icon.png testimgs/amigaicon/amigaicon.info
```

### List and export collection entries

Use zero-based indices from `-collection`. Listing and entry inspection read
headers without rendering pixels. Use a separate output for entry edits.

```sh
picsetgo -collection scan.tiff
picsetgo -entry 1 -info-json scan.tiff
picsetgo -entry 1 -metadata-json scan.tiff
picsetgo -entry 1 -metadata-policy preserve -o page.png scan.tiff
picsetgo -entry 1 -set-title "Second page" -o edited.tiff scan.tiff
picsetgo -entry 2 -set-metadata frameDuration=120 -o edited.gif clip.gif
picsetgo -export-all -format png -o icons.zip app.ico
```

The ZIP contains numbered files starting at `00000`. It uses the chosen
encoder's options and omits optional source metadata. Use a single entry
with `-metadata-policy` to transfer metadata during conversion. The existing
`-texture-index` and `-mip-level` flags remain available separately.

### Terminal preview

Use `-preview` in a Sixel-capable terminal to display the image. The preview
preserves the aspect ratio, fits within 320 × 240 pixels and leaves smaller
images at their original size. Animations use their primary image.

```bash
picsetgo -preview input.kra
picsetgo -preview -o output.png input.iff
picsetgo -format sixel -o output.six input.qoi
```

With `-preview` alone, Picsetgo reads the image and writes the Sixel stream to
stdout. With `-o` or `-format`, it also saves the requested export and previews
that result. Status and warnings go to stderr. `-info` still suppresses the
file export, and the JSON options retain their existing precedence.

Sixel output uses up to 256 palette colors and RGB percentages. Alpha below
128 leaves the terminal background visible. Import `formats/sixel` or
`formats/all` to use the encoder through the shared Go export API.
[DEC Sixel programming reference](https://vt100.net/docs/vt3xx-gp/chapter14.html)

### CLI diagnostics

`-info` prints decoded image information as text. `-info-json` prints one JSON
object with `format`, `width`, `height`, `frameCount`, `meta` and `warnings`:

```bash
go run ./cmd/picsetgo -info-json input.dds
```

For example, a one-frame DXT5 texture might produce:

```json
{
  "format": "dds",
  "width": 256,
  "height": 256,
  "frameCount": 1,
  "meta": {"width": 256, "height": 256, "compression": "DXT5"},
  "warnings": []
}
```

Still images count as one frame; animations report the decoded frame count.
Empty metadata and warnings are `{}` and `[]`. Without `-entry`, both info modes fully decode
the input and write no image, even when `-o` is supplied. `-info-json` takes
precedence over `-info`; `-formats-json` retains precedence over both.

Structured hardware metadata takes precedence over raw decoder fields in CLI
output. For example, DDS DX10 reports `alphaMode: "Straight"` and
`dxgiFormat: "Format 78"`; the Go decoder retains numeric codes in `Image.Meta`.

Conversion and both info modes print non-fatal decoder notes as `warning: ...`
on stderr. Warnings also appear in the JSON object's `warnings` array, while
stdout remains valid JSON. Warnings alone do not change the successful exit
status. If decoding fails, the CLI reports an error and exits with a nonzero status.

When a decoder recovers from a recognizable defect, its warning describes
what it found. For example, a 100-pixel-wide ILBM with unpadded bitplane
rows reports 13 bytes per row where 14 were expected. Detection uses the
bitmap data itself. The Go API exposes the same messages in `Image.Warnings`,
and the browser converter displays them alongside the result.

### Inspect and edit metadata

Use `-metadata` for a summary or `-metadata-json` for the complete metadata
model, including base64-encoded native blocks. These commands bypass the
pixel decoder. The input format is detected from the contents. Use
`-metadata-format tga` for legacy TGA files without the identifying footer.
Selective builds include metadata adapters for the chosen `FORMATS` packages.

```sh
picsetgo -metadata photo.jpg
picsetgo -metadata-json picture.iff
picsetgo -set-title "Landscape" -set-copyright "Copyright 2026" -o titled.iff picture.iff
picsetgo -set-author "Bodo Hinüber" -add-metadata "authors=Ada" -o credits.png picture.png
picsetgo -set-metadata "description=North Sea" -remove-metadata comments -o edited.png picture.png
picsetgo -copy-metadata source.jpg -o result.png target.png
picsetgo -metadata-strict -copy-metadata source.jpg -o result.iff target.iff
```

**Edits replace the input file unless you specify a separate destination
with `-o`.** The output always keeps the edited image's format and encoded
pixel data, regardless of the destination extension. Use metadata edit flags
separately from conversion, preview and `-info` options.

Use `-set-metadata field=value`, `-add-metadata field=value` and
`-remove-metadata field` in the desired order. An empty value such as
`-set-title=""` sets an empty string where supported. The shared field names
are `title`, `authors`, `comments`, `copyright`, `description`, `keywords`
and `software`. See [Metadata API](#metadata-api) for format restrictions.

By default, `-copy-metadata` copies the seven global fields above. Use
`-metadata-fields` to replace that selection with a comma-separated list.
The special selection `all` includes **GPS coordinates, camera and lens serial
numbers, capture dates, contact details and identifiers** when present.
Review the source before sharing a copy.

```sh
picsetgo -copy-metadata source.jpg -metadata-fields cameraModel,iso,licenseURL,rating -o result.png target.png
picsetgo -copy-metadata source.jpg -metadata-fields all -metadata-strict -o result.webp target.webp
```

A copy replaces selected values present in the source, then applies explicit
edits in command order. Unselected target fields and fields missing from the
source remain unchanged. The selection covers shared text, descriptive
fields, rights, equipment, capture settings, dates, GPS and print resolution.
Native packets, frames, orientation, color space and pixel layout stay with
the target. The CLI warns about fields the destination cannot represent and
fails if none can be copied. `-metadata-strict` aborts on any skipped field.
File-specific write errors always abort the operation. Ordinary field
removal can leave old bytes in the file.

### Comments and rights statements

```sh
picsetgo -set-metadata "comments=North Sea" -set-metadata "licenseURL=https://example.org/rights" -o noted.png photo.png
picsetgo -remove-comments -o shared.png noted.png
```

`comments` maps to IFF ANNO, JPEG COM, PNG Comment, EXIF UserComment and
[XMP exif:UserComment](https://developer.adobe.com/xmp/docs/xmp-namespaces/exif/).
JPEG prefers COM, then XMP, then EXIF. PNG prefers unlocalized text, then
XMP, then EXIF. Edits synchronize recognized copies. JPEG COM and PNG text
can hold multiple comments. An existing EXIF or XMP copy limits the edit to
one value. An incompatible edit fails before the file is replaced.

EXIF reads ASCII, JIS X 0208 and UTF-16. The JIS decoder uses
`golang.org/x/text` ([license](docs/licenses/x-text-LICENSE)).
New EXIF text uses ASCII when possible, otherwise UTF-16 in TIFF byte order
with a byte order mark. The encoded value is limited to 65,535 bytes,
including the encoding identifier. The container can impose a smaller limit.
Unknown encodings stay opaque. XMP edits update `x-default` and preserve
translations. Use `-remove-comments` to clear all translations and old
comment data during privacy cleanup.

In PNG, setting `licenseURL` writes both the custom `LicenseURL` keyword
in UTF-8 iTXt and the XMP `xmpRights:WebStatement` property. The first
unlocalized keyword wins on read. Removing the field clears both copies.
`-remove-comments` keeps the rights statement. `-remove-personal-data`
also removes it.

### Metadata sources and conflicts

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

### Additional descriptive fields

`Metadata.Descriptive` and the JSON `descriptive` object group the global
description, rights, identifiers and dates. Lists retain source order.
The `fields` map remains the source for exact strings, including explicitly
empty values and the original order of custom pairs. A missing rating and
a numeric rating of zero are distinct.

These keys work with XMP-capable adapters. Use `-set-metadata "rating=4.5"`
or `-add-metadata "category=Travel"` to edit them. A repeated field accepts
`-add-metadata` as well as replacement and removal.

| Fields | Values |
|---|---|
| `rating`, `label` | A rating of -1 means rejected, 0 means unrated, and values up to 5 can include fractions. Labels are text. |
| `category`, `categoryCode`, `language` | Repeated category names, a separate one-to-three character ASCII code and repeated language tags such as `de-DE`. |
| `custom` | Repeated `name=value` entries in the PicSetGo XMP sequence `Custom`. Names must be nonblank and contain no control characters or equals sign. Values may be empty or contain equals signs. |
| `modifiedAt` | Modification time in `YYYY:MM:DD HH:MM:SS` form, also included by the descriptive conversion policy. |
| `subtitle`, `source`, `credit` | Headline, source and credit line. |
| `contributor`, `publisher` | Repeated names. |
| `bylineTitle`, `captionWriter` | Author position and caption writer. IIM allows repeated values. Photoshop XMP stores one of each. |
| `dateCreated`, `timeCreated` | Content creation date (`YYYY-MM-DD`) and time (`HH:MM:SS±HH:MM`). XMP combines the two in `photoshop:DateCreated`. |
| `digitizationDate`, `digitizationTime` | Separate IIM components in the same syntax. XMP preserves these in the PicSetGo namespace independently of `digitizedAt`. |
| `countryCode`, `instructions`, `transmissionReference` | Three uppercase country code letters, editorial instructions and job reference. |
| `intellectualGenre`, `urgency`, `subjectCode` | Genre, a single priority digit and repeatable eight-digit IPTC subject codes. |
| `metadataDate`, `instanceID`, `identifier`, `rightsMarked` | RFC 3339 metadata timestamp, XMP instance ID, Dublin Core identifier and rights marker (`True` or `False`). |
| `dcFormat` | Dublin Core format declaration. Conversion to a different format skips the source declaration. |
| `contact`, `website` | Work email and URL in the IPTC creator contact structure. |
| `documentID`, `imageID`, `createdAt`, `digitizedAt` | Identifiers and RFC 3339 timestamps such as `2026-06-01T10:00:00+02:00`. |
| `creator`, `subject`, `copyrightYear`, `softwareVersion`, `organization`, `projectName` | PicSetGo XMP extension fields. The year takes four digits from 0001 to 9999. |

The mappings use [Dublin Core](https://developer.adobe.com/xmp/docs/xmp-namespaces/dc/),
[XMP Basic](https://developer.adobe.com/xmp/docs/xmp-namespaces/xmp/),
[Photoshop](https://developer.adobe.com/xmp/docs/xmp-namespaces/photoshop/)
and [IPTC contact info](https://exiv2.org/tags-xmp-iptc.html).
The extension namespace is `https://github.com/rabenauge/picsetgo/ns/1.0/`.
Other programs may ignore these extension properties. The existing `authors` and
`keywords` keys keep their `dc:creator` and `dc:subject` mappings.
JPEG and Photoshop also update mapped [IPTC/IIM datasets](https://exiv2.org/iptc.html)
for categories, headline, source, credit, contact, language, editorial fields
and program information. Each existing copy must fit its native limits.
The [field coverage report](docs/verification/2026-12-22-metadata-coverage.md)
lists the tested storage paths for each field.

Set the entire custom list with `-set-metadata`, append entries with
`-add-metadata` and clear the list with `-remove-metadata custom`. Go callers
can read all values of one key via `m.Descriptive.Custom["project"]` when
`m.Descriptive` is present. Personal data removal clears this entire list.

```sh
picsetgo -set-metadata "custom=project=Coast" -add-metadata "custom=project=Water" -o tagged.jpg photo.jpg
picsetgo -copy-metadata tagged.jpg -metadata-fields custom -o tagged.png target.png
```

### Technical image information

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

#### Retro graphics

For IFF ILBM, ACBM, PBM and ANIM, `-metadata` prints a compact `retro=`
summary and up to 64 `retro.cycle[n]` lines with the register range,
direction, state and available timing. Use `-metadata-json` for the full
`retro` object or inspect [`Metadata.Retro`](metadata/retro.go) in Go.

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

#### Color management and ICC profiles

`Metadata.Color` reports the embedded profile, its description, color space and
rendering intent when available. It also exposes declared gamma, transfer
function, primaries, CIE xy coordinates and CICP codes. For example, JPEG
APP2 segments form one profile and PNG iCCP data is decompressed on read.
`-metadata-json` includes the profile bytes as base64. The text summary omits
the binary data.

```sh
picsetgo -extract-icc-profile -o original.icc photo.jpg
picsetgo -set-icc-profile display.icc -o tagged.png image.png
picsetgo -remove-icc-profile -o untagged.webp image.webp
```

Extraction requires a new output file. Assignment and removal edit the input
unless `-o` is given. The registry exposes `SetICCProfile`, `RemoveICCProfile`
and their `File` variants. Check `canWriteICC` for support in JPEG, PNG,
WebP, TIFF, PSD/PSB, JPEG XR and still AVIF/HEIC/HEIF. Other readers can
expose embedded profiles for extraction. Assignment validates the
[ICC](https://www.color.org/specification/ICC.1-2022-05.pdf) v2/v4 header,
tag ranges and known color model, subject to container limits and a 16 MiB
profile limit. PNG rejects assignment alongside sRGB or cICP declarations.
Profile assignment changes how viewers interpret the existing samples.
It performs no color conversion. Text edits and merges leave profiles alone.
Removal drops the active declaration. Containers with offset tables may
retain old profile bytes in unused space.

#### HDR metadata

`Metadata.HDR` and the CLI's `hdr` section describe the source without
decoding pixels. `sampleType` distinguishes integer, half float, float,
shared exponent and mixed samples. `isHDR` is omitted when unknown.
PQ and HLG signal HDR. The inspector also recognizes HDR formats such as
Radiance RGBE/XYZE, floating-point OpenEXR and JPEG XR, 32-bit PSD and
BC6H textures. Integer precision alone does not determine dynamic range.

[PNG](https://www.w3.org/TR/png-3/) and the primary image in AVIF, HEIC
and HEIF can provide `maxCLL`, `maxFALL` and `masteringDisplay`. Luminance
uses cd/m². A zero content light level is unknown. The mastering display
has its own RGB primaries and white point, separate from `color`.

Radiance `exposure` and `colorCorrection` accumulate repeated factors.
OpenEXR can supply `whiteLuminance`. `toneMapping` names a reported method.
For `decoded.FromImage` this can describe the decoder's preview. Nondefault
JPEG XL rendering guidance appears separately in `toneMappingParameters`.
These read-only fields are excluded from text edits and transfers.

#### Print resolution, pixel shape and gamma

`technical.dpi` contains `x` and `y` in pixels per inch when both axes and
their physical unit are known. `technical.pixelAspectRatio` gives pixel
width divided by height, so twice the horizontal density gives a ratio
of 0.5. A ratio alone cannot establish DPI.

```sh
picsetgo -set-metadata dpi=300 -o print.jpg photo.jpg
picsetgo -set-metadata dpi=300:150 -set-metadata gamma=0.45455 -o print.png source.png
picsetgo -set-metadata pixelAspectRatio=3:2 -o wide.gif source.gif
```

The CLI and Go registry accept `dpi` as a shorthand for setting or removing
`xResolution`, `yResolution` and `resolutionUnit` together. Use `metadata.DPI`
in a patch or in an explicit field selection. Read the result through
`Metadata.Technical.DPI`. The registry expands the shorthand before calling
individual adapters. An existing [JFIF header](https://www.w3.org/Graphics/JPEG/jfif3.pdf)
requires integer densities from 1 to 65535. Removing the density keeps
the JFIF aspect ratio. PSD and PSB also update the Photoshop resolution
resource. PNG writes integer pixels per meter in `pHYs` alongside the more
precise resolution tags. OpenEXR reports [stored density and pixel shape](https://openexr.com/en/latest/StandardAttributes.html)
for the selected part.

`gamma` edits a declaration and can affect rendering. Stored pixels remain
unchanged. [PNG file gamma](https://www.w3.org/TR/png-3/#11gAMA) is rounded
to five decimal places. The writer rejects new gamma values alongside
`iCCP` or `cICP` and requires 0.45455 with `sRGB`. TGA stores an exact
positive fraction with 16-bit components. Conversion policies leave gamma
to the pixel encoder and report a skipped source gamma when selected.

### Merge and clear metadata

```sh
picsetgo -merge-metadata source.jpg -o merged.png target.png
picsetgo -merge-metadata source.jpg -metadata-fields authors,keywords -merge-mode union -o merged.png target.png
picsetgo -merge-metadata source.jpg -metadata-groups camera,lens -merge-mode replace -metadata-strict -o merged.png target.png
picsetgo -clear-metadata gps,location -o edited.jpg photo.jpg
picsetgo -clear-metadata descriptive -metadata-frame 0 -o edited.iff animation.iff
```

Merge and clear edit the target in place unless you supply `-o`. Use each
operation separately. By default merge considers title, authors, description,
copyright, comments, keywords and software. `-metadata-fields` selects fields
by name. `-metadata-groups` selects whole groups. Combining them selects
their union. Both operations work on global fields by default. An explicit
`-metadata-frame` selects one zero-based frame on both sides.

| `-merge-mode` | Behavior |
|---|---|
| `keep` (default) | Fill missing fields. An explicitly empty value counts as present. |
| `replace` | Replace the target values for each selected source field. |
| `union` | Keep the target order and append distinct source values for repeatable fields. Single-value fields keep their existing value. |
| `error` | Abort the whole edit on different values for a shared field. |

The groups are `descriptive`, `rights`, `camera`, `lens`, `gps`, `location` and
`custom`. Explicit `all` includes GPS, serial numbers and copyright. Technical,
animation and texture declarations and unknown vendor fields stay untouched.
`-metadata-strict` rejects the entire edit if a selected value cannot be
represented. The CLI reports conflicts and skipped fields. Clearing normalized
fields is for editing. Use the privacy options below to clean native packets
and redundant copies.

In Go, `Registry.PlanMerge(source, target, metadata.MergeUnion, opts)` and
`Registry.PlanClear(target, opts)` take `metadata.EditOptions`. Inspect the
returned `EditPlan` for conflicts, unchanged fields and skips. On success
pass its `Patch` to `Registry.Update` or `Registry.RewriteFile` for the target.
Planning leaves both inputs untouched.

### Query metadata capabilities

Run `picsetgo -metadata-capabilities jpeg` for one adapter or
`picsetgo -metadata-capabilities all` for a JSON object keyed by format.
The `fieldDefinitions` map describes normalized data types, editing groups,
possible multiplicity, copy eligibility and protection. `sensitive` is a hint.
Any free text can contain personal details. Use `fields` and `fieldConstraints`
to check what a specific adapter actually accepts. In Go, `metadata.LookupField`
returns a single definition and `metadata.FieldDefinitions` returns a snapshot
of the full catalog. Adapter-specific keys can exist outside this catalog.
Both commands work without an input image. Selective builds list only the
adapters they include.

In Go, `registry.Formats()` returns the sorted keys. Call
`caps, err := registry.Capabilities("jpeg")` for an independent snapshot.
`CanWrite`, `CanAdd` and `CanRemove` indicate whether at least one normalized
field supports the operation. Use `caps.Fields[metadata.ISO].Set` for the
specific operation and `caps.FieldConstraints[metadata.ISO]` for its accepted
syntax, encoding, units and limits. Missing limits are unspecified.
`SupportedStandards` includes native packets that may be read-only.
`SupportsRawMetadata` refers to original blocks in `Native`.
`SupportsCustomFields` includes KTX vendor keys configured with `WithTextKeys`.
Validate edits with `registry.Validate(format, patch)`. The writer also checks
the actual packets, remaining space, duplicate tags and file layout.

### Animation metadata

`-metadata-json` and `Metadata.Animation` report the frame count, canvas,
offsets, frame dimensions and playback timing. `duration` covers one pass
in milliseconds. `frameDurations` lists milliseconds in playback order.
For exact timing, divide each frame's `ticks` by its `timeBase` to get seconds.
Optional fields include disposal and blend modes, frame names, local metadata
and a background color in `#rrggbbaa` format.

```sh
picsetgo -metadata-json pointer.ani
picsetgo -set-metadata 'frame[1].frameDuration=120' -set-metadata loopCount=3 -o edited.gif input.gif
picsetgo -set-metadata frameDuration=1/60s -o edited.ani pointer.ani
picsetgo -set-metadata 'frame[0].title=Opening' -o named.iff animation.iff
```

Frame indices start at zero. In Go, set `Change.Frame` to the index and
use `metadata.Set` with `metadata.FrameDuration` or `metadata.Title`.
Omit the index on `frameDuration` to set every step. Changes apply in order.
Use integer milliseconds or a fraction of a second such as `1/60s`.
Values must fit the file's native timing exactly. `loopCount` counts complete
plays, including the first. Use `1` for once and `0` for infinite playback.
The CLI and registry edit control records while preserving encoded pixels.

| Format and registry key | Frame timing | Loop count and frame details |
|---|---|---|
| [GIF](https://www.w3.org/Graphics/GIF/spec-gif89a.txt) (`gif`) | 10 ms ticks | 0–65536 plays. The adapter converts GIF repeat counts and can insert missing graphic controls. Comments remain global. |
| [IFF ANIM](https://wiki.amigaos.net/wiki/ANIM_IFF_CEL_Animations) (`iff`) | Positive 1/60 s ticks | ANHD start times follow the edited durations. A missing first header or zero delay uses the decoder's 100 ms fallback. Direct ILBM frames can have names and local text. |
| [Windows ANI](https://www.daubnet.com/en/file-format-ani) (`ani`) | 1/60 s ticks | Each playback step references an ICO or CUR source by `sourceIndex`. Repeated uses can have different delays. CUR hotspots are reported when present. |
| [APNG](https://www.w3.org/TR/png-3/#apng-frame-control-chunk) (`png`) | Fraction of a second with 16-bit numerator and denominator | 0–2147483647 plays. A separate default image is excluded from playback. |
| [Animated WebP](https://developers.google.com/speed/webp/docs/riff_container) (`webp`) | Integer milliseconds up to 16777215 | 0–65535 plays. Frame offsets are in canvas pixels. |

IFF ANIM and ANI have no editable loop count. PNG and WebP timing edits
require an existing animation. For decoded images, `decoded.FromImage`
uses the retained playback data. Read the file directly for original
frame geometry and exact source timing.

### Photo and rights fields

The same keys work in `Metadata.Fields`, CLI edits and custom conversion
policies. JSON also includes typed `camera`, `gps`, `location`, `technical` and `rights`
sections when available. Missing coordinates and an absent flash flag are
distinct from a measured zero.

| Group | Keys and values |
|---|---|
| Equipment | `cameraMake`, `cameraModel`, `cameraSerial`, `lensMake`, `lensModel`, `lensSerial` |
| Exposure | `iso`, `fNumber`, `exposureTime` in seconds (for example `1/125`), `exposureCompensation` in EV (for example `-1/3`) |
| Optics | `focalLength` and `focalLength35mm` in mm. `focusDistance` is the EXIF subject distance in meters or `infinity`. |
| Settings | `whiteBalance` (0 auto, 1 manual), `exposureProgram` (0–8), `meteringMode` (0–6 or 255) and `flash` (7-bit EXIF mask) |
| Focal plane | `focalPlaneXResolution` and `focalPlaneYResolution` in pixels per `focalPlaneResolutionUnit` (1 unspecified, 2 inch, 3 cm, 4 mm, 5 µm) |
| Capture ID | `imageID` also appears as `camera.captureID`. Native EXIF writes require 32 hexadecimal digits. |
| Place | `country`, `region`, `city` and `locationDescription` (sublocation). `-remove-gps` also removes these names. |
| Time | `dateTimeOriginal`, `modifiedAt` and local `digitizedAt` use `YYYY:MM:DD HH:MM:SS`. With a known offset, `digitizedAt` also supports RFC 3339. |
| Time components | `offsetTimeOriginal`, `offsetTime`, `offsetTimeDigitized` use signed offsets such as `+02:00`. `subSecTimeOriginal`, `subSecTime`, `subSecTimeDigitized` preserve digits such as `007`. |
| Additional EXIF | `cameraOwnerName`, `lensSpecification` (four fractions such as `24/1 70/1 28/10 40/10`), `digitalZoomRatio` and the EXIF codes `lightSource`, `exposureMode`, `sceneCaptureType`, `contrast`, `saturation`, `sharpness`. |
| GPS log | `gpsDateStamp` (`YYYY:MM:DD`) and `gpsTimeStamp` (`HH:MM:SS` with optional fractions) are UTC. `gpsSpeedRef` selects km/h (`K`), mph (`M`) or knots (`N`) for `gpsSpeed`. `gpsMapDatum` names the geodetic datum. |
| Position | `gpsLatitude` and `gpsLongitude` in decimal degrees, south and west negative. `gpsAltitude` in meters. `gpsDirection` in degrees from 0 up to 360 exclusive. `gpsDirectionRef` is `T` or `M`. |
| Image | `xResolution`, `yResolution` and the EXIF codes `resolutionUnit`, `orientation` and `colorSpace`. KTX keeps its own axis syntax for `orientation`. |
| Rights | `rightsHolder` accepts multiple values. `license` maps to the Creative Commons license resource, `licenseURL` to the rights statement and `rightsUsageTerms` to the default language alternative. |

```sh
picsetgo -set-metadata "iso=400" -set-metadata "exposureTime=1/125" -o edited.jpg photo.jpg
picsetgo -set-metadata "exposureCompensation=-1/3" -set-metadata "city=Hamburg" -o tagged.jpg photo.jpg
picsetgo -add-metadata "rightsHolder=Ada" -set-metadata "rightsUsageTerms=Private use" -o licensed.png picture.png
picsetgo -metadata-json edited.jpg
```

JPEG, PNG, WebP, TIFF, PSD/PSB, AVIF, HEIC, HEIF, JPEG XL, JP2 and JPEG XR
use XMP for new photo and rights fields by default. Existing native photo
tags are updated where supported. Native EXIF text must fit its encoding.
Editing orientation changes the display instruction and leaves stored
pixels untouched. For privacy cleanup use the dedicated removal options
below. Ordinary field removal can leave unreferenced bytes behind.

The `camera` view decodes `flashFired` and `flashMode` from `flash`. Mode 0
means unknown, 1 compulsory firing, 2 suppressed and 3 auto. For example,
`flash=25` means auto with the flash fired. Edit or remove the whole mask
with `-set-metadata flash=25` or `-remove-metadata flash`. Infinite subject
distance appears as `focusAtInfinity: true` with the numeric distance omitted.

Place names use [Photoshop XMP](https://exiv2.org/tags-xmp-photoshop.html),
[IPTC Core XMP](https://exiv2.org/tags-xmp-iptc.html) and
[IPTC/IIM](https://exiv2.org/iptc.html) where supported.
The mappings follow the [EXIF tag tables](https://exiv2.org/tags.html),
[EXIF properties in XMP](https://developer.adobe.com/xmp/docs/xmp-namespaces/exif/)
and [XMP rights properties](https://developer.adobe.com/xmp/docs/xmp-namespaces/xmp-rights/).

### Remove sensitive metadata without re-encoding

**Use `-o` to keep the original.** With no output path the CLI replaces
the input after a successful cleanup. Combine privacy flags in a single
command. Run inspection, normal edits and conversions separately.

```sh
picsetgo -remove-gps -remove-camera-serial -remove-lens-serial -o clean.jpg photo.jpg
picsetgo -remove-personal-data -keep-copyright -o public.webp original.webp
picsetgo -strip-metadata -o clean.png original.png
picsetgo -metadata clean.png
```

| CLI flag | Go action in `metadata` | Scope |
|---|---|---|
| `-remove-gps` | `RemoveGPS` | GPS coordinates and recognized location fields, including city, country and GeoTIFF tags. |
| `-remove-camera-serial` | `RemoveCameraSerial` | Body and camera serial identifiers. |
| `-remove-lens-serial` | `RemoveLensSerial` | Lens serial identifiers. |
| `-remove-thumbnails` | `RemoveThumbnails` | Recognized embedded thumbnails and previews. |
| `-remove-history` | `RemoveHistory` | Editing history, document identifiers and modification records. |
| `-remove-comments` | `RemoveComments` | Comment records, including EXIF UserComment and localized PNG comments. |
| `-remove-personal-data` | `RemovePersonalData` | All six actions above plus recognized authors, owners, contact information, descriptions, keywords, capture dates and rights notices. Titles can remain. |
| `-strip-metadata` | `StripMetadata` | Remove optional metadata covered by the adapter. Keep image streams and data needed for playback and color rendering. |
| `-keep-copyright` | `KeepCopyright` | Retain copyright notices with either of the preceding two actions. XMP stripping retains the normalized default notice. |

Cleanup processes repeated packets, including [EXIF directories](https://exiv2.org/Exif2-2.PDF),
[XMP and IPTC fields](https://exiv2.org/conversion.html) and
[Photoshop resources](https://www.adobe.com/devnet-apps/photoshop/fileformatashtml/).
EXIF MakerNotes may contain private copies of several fields. Any removal
action drops that opaque block as a whole. Removing orientation or physical
dimensions can affect how viewers display the unchanged encoded image.

The full build supports JPEG, PNG, WebP, TIFF and BigTIFF (all pages),
PSD and PSB document resources, IFF including ANIM frames, GIF, TGA,
Radiance HDR, OpenEXR, KTX1 and KTX2, JP2, JPEG XL, JPEG XR and still
AVIF, HEIC and HEIF. Camera RAW, raw J2K, DDS and the read-only texture
formats have no privacy writer.
Some layouts require an error, including multi-picture JPEG, indexed HEIF
sequences, overlapping TIFF ranges and selective edits to extended JPEG
XMP or nested JPEG XR directories. On failure the file helper leaves an
existing destination intact.

**Cleanup cannot guarantee anonymity.** Private blocks, retained profiles,
layer names, free text, notices, filenames and the image itself may reveal
personal information. Inspect the result before sharing. Cleanup does not
securely erase earlier copies on disk.

### Metadata policies during conversion

Use `-metadata-policy` with an image export to choose which source fields
follow the pixels. Without this option, each encoder keeps its usual behavior.
Conversion encodes the image again, so pixel quality depends on the encoder.

```sh
picsetgo -metadata-policy preserve -o output.png input.iff
picsetgo -metadata-policy privacy -o public.webp photo.jpg
picsetgo -metadata-policy custom -metadata-fields title,authors -metadata-strict -o credits.png input.iff
```

| Policy | Source metadata selected |
|---|---|
| `preserve` | The embedded ICC profile and all compatible normalized fields, including GPS coordinates, serial numbers and matching animation frames. |
| `none` | No optional source metadata. The encoder still writes required image and playback data. |
| `descriptive` | The seven shared text fields, additional descriptive fields including contacts, rights and license fields, and OpenEXR `owner`. |
| `technical` | The embedded ICC profile, compatible pixel geometry, density, resolution, ISO, f-number, exposure time, focal length and flash. The destination encoder determines orientation, swizzle, alpha mode and other color declarations. |
| `copyright-only` | Only `copyright`. |
| `privacy` | Only `title`, `copyright`, `pixelAspectRatio` and pixel density (`pixelsPerMeter` or its DPI equivalent). Retained text can identify people. This policy cannot guarantee anonymity. |
| `custom` | The comma-separated field names in `-metadata-fields`. |
| `strict` | The embedded ICC profile and all normalized fields. With `-metadata-fields`, only the named normalized fields are selected. Fail on any selected loss. |

The CLI warns about skipped fields. Add `-metadata-strict` to any policy
to fail before writing the destination on such a loss. Selection and strict
checking cover normalized global and frame fields and the selected ICC
profile. Other raw packets, embedded previews and camera records outside
those fields are excluded.
An unavailable source adapter produces a warning in ordinary mode and an
error in strict mode. OpenRaster re-exports with retained layer names
support only `preserve` among the explicit policies.

ICC transfer copies the profile byte for byte without converting colors.
AVIF, JPEG, PNG, TIFF and WebP support compatible profiles on export.
If the output cannot carry the profile, for example when converting a
grayscale PNG to WebP, the CLI reports `skipped iccProfile`. The same
applies to JPEG XL, Camera RAW and tone-mapped or floating-point previews
where the source profile may no longer describe the decoded pixels.
Policies that exclude profiles omit them silently.

With a metadata policy other than `none`, the CLI also warns when an
animation becomes a still, the frame count changes, delays are rounded or
the number of plays changes. Timing warnings give the number of affected
frames and the first changed delay. `preserve` and `strict` without a field
list also report a lower embedded preview count. These warnings do not
block a strict export. Use `-animation all` to reject a still-only target
when the decoder supplied frames.

Skipped fields use zero-based paths such as `frame[1].title`. A bare
`title` belongs to the whole image. When only the tags need changing,
edit the metadata directly.
The [round-trip audit](docs/verification/2026-12-22-metadata-roundtrip.md)
shows which fields survived each tested conversion.

`pixelAspectRatio` is physical pixel width to height, such as `10:11`.
[IFF BMHD](https://wiki.amigaos.net/wiki/ILBM_IFF_Interleaved_Bitmap)
stores those dimensions directly. [PNG pHYs](https://www.w3.org/TR/png-3/#11pHYs)
stores horizontal and vertical densities, so the ratio is inverted on disk.
When both resolution axes round to the PNG pixels-per-meter values,
`privacy` keeps the more precise DPI on targets that support it. If the
values disagree, the PNG density takes precedence for both axes.
For PNG `pixelsPerMeter` values such as `6000:3000`, export to IFF retains
the reduced pixel ratio `1:2` and reports the loss of absolute density.

## Library usage

### Image collections

Open one file, inspect its directory and decode only the entries you need.
The standard `Decode` and `DecodeFile` calls keep their existing selection rules.

```go
import (
    "io"

    "github.com/rabenauge/picsetgo"
    _ "github.com/rabenauge/picsetgo/formats/all"
)

func exportPage(path string, index int, dst io.Writer) error {
    c, err := picsetgo.OpenCollection(path)
    if err != nil {
        return err
    }
    defer c.Close()
    return c.Export(index, dst, "png", nil)
}
```

| Input | Entries in the collection |
| --- | --- |
| Ordinary stills | One `image` |
| Classic TIFF and JPEG XR | One `page` per main directory |
| ICO, CUR and ICNS | Individual `icon` renditions, with CUR hotspots |
| GIF, APNG, WebP, ANI and IFF ANIM | Displayed `frame` canvases in playback order. A separate APNG poster is the first `image` |
| TPL, DDS, KTX2, Basis and BLP | Base `texture` and available `mipLevel` entries per supported texture |
| OpenRaster | Composite `image` followed by PNG-backed `layer` entries |
| JPEG and PSD/PSB | Primary `image` and supported embedded `preview` entries |
| Camera RAW | Embedded `preview` images in decoder preference order |
| Multipart OpenEXR | Named `part` entries. The pixel decoder supports flat parts |

- `OpenCollectionReader` buffers a bounded stream and leaves it open.
  `OpenCollectionBytes` borrows the bytes. Keep them unchanged until all
  views are closed and reads have finished. `OpenCollection` closes the
  file after buffering. The index holds up to 65,535 entries.
- `Len()`, `Entries()` and `Info(i)` expose descriptors without pixel decoding.
  Zero dimensions mean unknown. Select by `Index`. `SourceIndex` identifies
  the native page, texture or playback step. `Level` counts from zero.
  `Delay` is in centiseconds. `Ticks / TimeBase` gives the original duration
  in seconds when available.
- `Decode(i)`, `DecodeWithLimits(i, limits)` and `Preview(i, opts)` work
  on one entry. Animation decoding can replay earlier frame data. A preview
  may require the selected raster to fit the decode budget before scaling.
  Invalid indices wrap `ErrEntryIndex`. Closing releases the input and index.
- `GlobalMetadata()` reads the default native metadata, including the first
  directory for paged formats. `Metadata(i)` includes the descriptor,
  selected page or part fields and the individual playback step when present.
  `UpdateMetadata(i, dst, patch)` writes a complete edited copy for supported
  entries. Use `UpdateGlobalMetadata(dst, patch)` for container fields.
  Unsupported edits return an error. The source remains unchanged.
- `formats/all` installs the default metadata registry. For individual
  codec imports, use `view := c.WithMetadataRegistry(r)` with your own
  registry. Without a suitable adapter, inspection returns basic geometry
  and entry information.
- `Export(i, dst, format, options)` encodes one raster. `ExportAll(dst,
  format, options)` streams a ZIP in index order. Discard partial output
  after an error. Both use the normal encoders without implicit metadata transfer.
- `DecoderCapabilities.SupportsCollection` indicates a native
  `CollectionDecoder` implementation. Other decoders use the single-image
  fallback. See the [browser API](docs/wasm.md#image-collections) for JavaScript.

### Metadata API

The optional `github.com/rabenauge/picsetgo/metadata` core uses only the
Go standard library. The `metadata/all` package provides a ready-to-use
registry with file detection. It includes the Camera RAW importer, which
also registers that decoder with PicSetGo.

```go
import (
    "github.com/rabenauge/picsetgo/metadata"
    "github.com/rabenauge/picsetgo/metadata/all"
)

registry, err := all.NewRegistry()
if err != nil {
    return err
}
m, err := registry.ReadFile(ctx, "", "source.jpg")
if err != nil {
    return err
}
plan, err := registry.MapToFormat(m.Fields, "png", metadata.TransferOptions{Strict: true})
if err != nil {
    return err
}
err = registry.RewriteFile(ctx, "png", "target.png", "result.png", plan.Patch)
```

An empty format requests content detection for file operations. For
random-access input, `all.Detect(ctx, readerAt, size)` returns a registry key
without moving the stream position. It probes Camera RAW before classic
TIFF and limits the leading file type box to 1 MiB. The adapter validates
the actual file. For a smaller dependency set, register individual adapters
on a zero-value `metadata.Registry` and pass explicit keys, or provide your
own detector with `metadata.NewRegistry(detect)`. The stream methods
`Read` and `Update` always take explicit format keys.

Use `registry.UpdateFile(ctx, "", path, patch)` for in-place edits or
`registry.RemoveFile(ctx, "", path, metadata.Comments)` for field removal.
File writes stage a temporary file in the destination directory and call
`os.Rename` after a successful rewrite, sync and close. Atomic replacement
depends on the platform and filesystem. Existing destinations must be
regular files. Replacement preserves permission bits but creates a new
file, so ownership, hard links and extended attributes may change.
Use a separate destination when these attributes must be retained.

`MapToFormat` returns the proposed patch and a `Skipped` list with reasons.
Use `metadata.TransferOptions{Fields: []metadata.Field{metadata.CameraModel, metadata.LicenseURL}}`
for a selection or `metadata.TransferOptions{All: true}` for all portable
fields including private information. The two options are mutually exclusive.
The zero value keeps the seven-field default.
The writer checks additional constraints of the actual target file.

Use `registry.SanitizeFile` for [privacy cleanup](#remove-sensitive-metadata-without-re-encoding).
Combine actions with bitwise OR. An empty format requests detection, and
equal source and destination paths request staged in-place replacement.

```go
actions := metadata.RemovePersonalData | metadata.KeepCopyright
err = registry.SanitizeFile(ctx, "", "photo.jpg", "public.jpg", actions)
```

For streams, call `registry.Sanitize(ctx, "jpeg", src, dst, actions)` with
separate streams and discard any partial output on error. Check
`Capabilities.CanSanitize` for adapter support. The adapter checks the
specific file layout during cleanup.

For an image conversion, import `github.com/rabenauge/picsetgo/metadata/decoded`.
Given the registry and source metadata `m` above and a decoded image `img`
from the same source, use the following call for a strict PNG export.

```go
data, plan, err := decoded.EncodeBytes(ctx, registry, img, "png", decoded.EncodeOptions{
    Source: m,
    Transfer: metadata.ConversionOptions{
        Policy: metadata.PolicyPreserve,
        Strict: true,
    },
})
if err != nil {
    return err
}
```

`data` holds the converted file. Check `plan.Warnings` for preview and
playback changes. Inspect `plan.Skipped` for reasons even on a strict
failure, which returns no bytes. Each skipped field has an optional
`Frame` index and a `Path()` method. For a custom selection use
`Policy: metadata.PolicyCustom` and `Fields: []metadata.Field{metadata.Title, metadata.Authors}`.
To plan changes separately, call `registry.PlanConversion(src, dst, options)`
with the metadata of a freshly encoded destination. Include its animation
and preview details for comparison. Missing animation metadata describes
a still image. Its format key and frame fields determine which fields
can be transferred. If `plan.CopyICC`
is true, apply `registry.SetICCProfile` with `src.Color.ICCProfile` after
the field patch, even when the patch is empty. The writer validates the
profile against the encoded file. `decoded.EncodeBytes` handles both steps.

| Registry key | Available metadata | Editing behavior |
|---|---|---|
| `iff` | ILBM, ACBM, PBM and ANIM. Title (`NAME`), author (`AUTH`), copyright (`(c) `), repeated comments (`ANNO`). | Global text edits target the outer FORM. Set `Change.Frame` to a zero-based index for a direct ILBM frame of ANIM. Text accepts printable ASCII and LF. Set `pixelAspectRatio` in BMHD (first frame for ANIM), with both values in 1..255. Unmapped `TEXT` and recognized technical chunks are accessible in `Native`. |
| `png` | `tEXt`, `zTXt` and `iTXt`. Title, author, description, comment, copyright, software and the custom `Keywords` and `LicenseURL` keywords. Photo fields use eXIf and XMP. | Each unlocalized chunk supplies one value. Shared fields prefer unlocalized PNG text, then XMP, then EXIF. Edits synchronize recognized copies. New text uses UTF-8 iTXt. Set or remove `pixelAspectRatio` or `pixelsPerMeter` in the same pHYs chunk. Localized iTXt, unknown chunks, IDAT and APNG frame data are preserved during normalized edits. |
| `jpeg` | Standard XMP, EXIF text and photo tags, Photoshop IPTC/IIM and COM. | Reads prefer XMP, then IPTC, then EXIF. Edits update existing copies of the field. New descriptive fields default to XMP. Use `jpeg.Adapter{NewFieldStandard: "EXIF"}` or `"IPTC"` to select native storage for a new field. New comments use COM by default. Explicit `"EXIF"` or `"XMP"` selects UserComment. |
| `webp` | Global XMP and EXIF text and photo tags in still and animated WebP. ICC profiles are available in `Native`. | Edits update existing copies in both standards. New fields use XMP by default. Use `webp.Adapter{NewFieldStandard: "EXIF"}` for supported new EXIF fields. Simple VP8 and VP8L images gain a VP8X header when the first metadata chunk is added. |
| `tiff` | Per-page XMP, EXIF and native ImageDescription, Artist, Copyright and Software tags in classic TIFF and BigTIFF, in either byte order. | Reads prefer XMP. Edits update existing copies. New fields use XMP by default. Use `tiff.Adapter{NewFieldStandard: "TIFF"}` to create supported native tags. |
| `psd` | Document-level XMP, EXIF photo tags and IPTC/IIM in PSD and PSB. Embedded ICC profiles are available in `Native`. | New fields use XMP by default. Use `psd.Adapter{NewFieldStandard: "IPTC"}` to create a supported IIM field. Edits synchronize existing XMP, EXIF and IIM copies. |
| `tga` | Author name, comments, software ID and version, gamma and pixel aspect ratio in the TGA 2.0 Extension Area. Image ID and extension bytes are available in `Native`. | Set or remove an author or software ID of up to 40 printable ASCII characters. Set, append or remove comments, up to four lines of 80 characters each. |
| `ani` | Windows RIFF ACON cursor steps, icon indices, hotspots and timing tables. | Edit the default or per-step rate while preserving embedded ICO and CUR images. |
| `gif` | Document-level comments in GIF87a and GIF89a. Each text comment supplies one value in file order. | Set, append or remove text comments. New text accepts printable ASCII, tab, CR and LF. Opaque comments remain in `Native` and survive text edits. |
| `openexr` | Per-part comments, image owner and raw attributes in scanline, tiled, multipart and deep OpenEXR files. | Set or remove one UTF-8 string per field. Rewrites update chunk offsets and copy all pixel chunks verbatim. |
| `radiance` | Comments, dimensions and raw header lines in Radiance RGBE and XYZE pictures. | Set, append or remove explicit `#` comment lines. Rewrites preserve technical declarations, command history and stored scanlines. |
| `cameraraw` | Capture information, stored previews and available EXIF, XMP, IPTC and ICC packets from supported Camera RAW families. | Read-only. |
| `astc`, `basis`, `pkm`, `pvr` | Block geometry, compression and declared color space. Includes 3D ASTC, Basis collections, PowerVR v2/v3 and Dreamcast PVRT. | Read-only. |
| `vtf`, `blp` | Source texture flags, faces and frame counts, BLP encoding and populated mip levels. | Read-only. |
| `tim`, `tim2`, `gim` | PlayStation image formats and palettes, TIM video memory coordinates and picture counts. | Read-only. |
| `tpl`, `bti`, `tex0`, `gvr`, `xvr` | GameCube, Wii and Xbox formats, embedded palette details and available sampler settings. | Read-only. |
| `ktx1`, `ktx2` | Texture geometry, native format IDs, mipmaps and original key/value data, including texture formats outside the pixel decoders' coverage. | Set or remove orientation and configured vendor text fields. KTX2 also supports swizzle and writer identification. Use `RewriteKeys` for opaque vendor values. |
| `dds` | Legacy and DX10 texture headers with native format IDs, mipmaps, arrays, cubemap faces, volumes and alpha modes when declared. | Edit `alphaMode` in DX10 and standard DXT2–DXT5 files. Set `sRGB` on matching DXGI formats. |
| `avif`, `heic`, `heif` | The primary picture's XMP, EXIF text and photo tags, ICC profiles and coded dimensions. | Edit the primary picture's descriptive fields in still containers. New fields use XMP by default. Use `heif.Adapter{NewFieldStandard: "EXIF"}` to store supported new fields in EXIF. |
| `jpegxl` | Document-level XMP and EXIF text and photo tags, oriented dimensions and any embedded ICC profile. XML and JUMBF boxes are available in `Native`. | New fields use XMP by default. Use `jpegxl.Adapter{NewFieldStandard: "EXIF"}` for supported new EXIF fields. The first metadata edit on a raw codestream wraps it in a JPEG XL container. |
| `jp2` | XMP and EXIF from UUID boxes, plus ICC profiles, native IPTC, XML and other UUID payloads. | Edit document-level EXIF and XMP. New fields use XMP by default. Use `jpeg2000.Adapter{NewFieldStandard: "EXIF"}` for supported new EXIF fields. |
| `j2k` | Raw JPEG 2000 dimensions, component precisions, signedness and tile dimensions from the SIZ marker. | Read-only. |
| `jpegxr` | Per-image XMP and native UTF-8 fields in JPEG XR, Windows Media Photo and HD Photo. ICC, IPTC and original EXIF and GPS directory data are available in `Native`. | Set `Page` to select a zero-based directory. New fields use XMP by default. Use `jpegxr.Adapter{NewFieldStandard: "JXR"}` for supported new UTF-8 tags. |

JPEG, WebP, TIFF, Photoshop and HEIF XMP support Dublin Core title, description, rights, creator and subject,
plus XMP CreatorTool and exif:UserComment. Setting a language alternative edits `x-default` and
preserves translations. Removing the field removes its alternatives. EXIF
supports description, artist, copyright, software, UserComment and the photo fields above. IPTC supports object
name, by-line, caption, copyright and keywords. Native length and encoding
constraints apply to each edited copy. Extended XMP is available as raw data.
Descriptive edits involving Extended XMP and edits to multi-picture JPEGs
return an error. EXIF removal drops the tag reference. Old bytes can remain
in unreferenced TIFF space.

WebP reads prefer XMP when both standards contain a field. Conflicting values
produce a warning and both original packets remain accessible in `Native`.
The adapter accepts up to 16 MiB of EXIF, XMP and ICC data combined. For
repeated EXIF or XMP chunks it reads the first, exposes all copies, and
rejects edits that could leave conflicting copies. UTF-16 and UTF-32 XMP
packets with a recognized byte order are available as native data. Normalized
XMP editing uses UTF-8. WebP edits preserve compressed image and alpha data.
Timing edits change only the requested ANIM and ANMF control values.
The WebP packet size limit is independent of JPEG's APP1 segment limit.
[WebP container specification](https://developers.google.com/speed/webp/docs/riff_container)

TIFF defaults to the first page. Register `tiff.Adapter{Page: 1}` to read or edit
the second page. The result includes its zero-based `PageIndex`, the total
`PageCount` in the main directory chain and the selected page's dimensions.
DocumentName, PageName, ICC, IPTC and Photoshop resource tags are available
as raw blocks in `Native`. When ImageDescription contains an OME-XML or ImageJ
stack header, the adapter preserves it as native data and uses XMP for captions
by default. Recognized metadata on the selected page is limited
to 16 MiB. Edits append replacement directories and retain compressed strips,
tiles and private data at their original offsets. A removal drops the active
reference, so previous values can remain in the file. TIFFs with a GDAL
declaration requiring directories before pixel data support reads and byte-exact
no-op updates. See the [BigTIFF design](https://libtiff.gitlab.io/libtiff/specification/bigtiff.html),
[OME-TIFF specification](https://ome-model.readthedocs.io/en/stable/ome-tiff/specification.html)
and [GDAL layout declaration](https://gdal.org/en/stable/drivers/raster/cog.html#header-ghost-area).

Use the registry key `"psd"` for both Photoshop variants. A read reports
`Variant` as `"PSD"` or `"PSB"`. The editable fields are title, description,
authors and keywords. If XMP and IPTC disagree about a field,
the adapter reports a warning and uses the XMP value as the starting point
for edits. It updates existing IPTC digests when the IIM data changes.
An ambiguous source or a stale digest blocks edits that depend on it.
The 16 MiB metadata budget covers XMP, IPTC, embedded ICC profiles and the
Photoshop IPTC digest and resolution record. Other resources, layer and mask data, and the saved
composite pass through byte for byte. [Adobe Photoshop file format specification](https://www.adobe.com/devnet-apps/photoshop/fileformatashtml/)

TGA supports raw and RLE color-mapped, truecolor and grayscale images. Supply
one string per comment line. Empty interior lines are preserved. Use `Remove`
to clear a field. The first edit that needs an extension adds the standard
495-byte area and, for original-format images, a TGA 2.0 footer. Palette,
raster and developer data retain their offsets. A newly created extension
marks standard declared alpha channels as straight alpha. If an 8-bit alpha
channel is present in the pixel or palette layout but the header declares
zero attribute bits, creating the extension requires fully opaque samples.
Existing extensions retain their attribute type. Edit `softwareVersion`
independently of `software` using two decimal places and an optional letter
such as `1.17b`. Both components of `pixelAspectRatio` must fit in 1..65535.
Nonstandard extension sizes are available as raw data. Legacy interleaved
images and legacy RLE repeats that span rows support reads and byte-exact
no-op updates. [Truevision TGA file format specification](https://raw.githubusercontent.com/DEAKSoftware/Truevision-TGA/master/truevision-tga.pdf)

GIF accepts `pixelAspectRatio` values exactly representable in steps of
1/64 from 16/64 through 270/64. Remove the field to mark the ratio unknown.
GIF edits keep existing comment positions and append extra values after the
last text comment. The first comment goes before the first graphic so readers
can find it when opening the file. Changing the comment list in a GIF87a
stream promotes it to GIF89a if comments remain. An empty string stores an
empty comment. The adapter accepts up to 16,384 comments and
16 MiB of comment payloads in total. Comment edits preserve compressed frames,
palettes, timing and application extensions byte for byte. [GIF89a specification, section 24](https://www.w3.org/Graphics/GIF/spec-gif89a.txt)

OpenEXR defaults to the first image part. Register `openexr.Adapter{Part: 1}`
to select the second part. The result reports the data-window dimensions,
the part type, the selected `PageIndex` and the total `PageCount`. Each
`Native` block contains the complete serialized header attribute, including
its name, type, length and payload. Read stops at the end of the headers,
which have a combined 16 MiB limit. Set `metadata.Comments` or `openexr.Owner`
to an empty string for a present empty value, or use `Remove` to delete the
attribute. Edits validate the chunk offset tables and chunk headers.
[OpenEXR file layout](https://openexr.com/en/latest/OpenEXRFileLayout.html)
[OpenEXR standard attributes](https://openexr.com/en/latest/StandardAttributes.html)

Radiance reads through the resolution line and reports RGBE or XYZE in
`Variant`. Native blocks contain the original header lines and line endings,
including repeated assignments such as `EXPOSURE` and `COLORCORR`. Each
editable comment is one line of printable ASCII or tabs, up to 2,043 bytes
for new values. Use an empty string for an empty comment. Comments with
other bytes and embedded `#?` identifiers remain available in `Native`.
Rewrites validate the picture framing and the flat, legacy RLE or
component-RLE scanlines, then copy the raster byte for byte. The image
decoder validates and applies the values of the color declarations.
The header limit is 1 MiB and 16,384 lines. [Radiance file format](https://radsite.lbl.gov/radiance/refer/filefmts.pdf#page=29)

The Camera RAW adapter uses the existing Camera RAW importer and its
content detection. It reports the recognized family in `Variant` and
documented sensor dimensions in `Width` and `Height` when available.
`Camera.SensorWidth` and `Camera.SensorHeight` give these dimensions in pixels.
`Camera.SensorResolution` is their product. Preview size and print DPI never
supply sensor dimensions. The RAW adapter is read-only. It uses embedded
XMP and IPTC/IIM to fill missing capture and place fields. The original
timestamp and its recorded UTC offset are separate fields from the same source. `Native` keeps available
packets from the container and the inspected previews with their source.
`Previews` lists the previews whose headers
could be read, largest first, with dimensions, source and orientation when
known. Contiguous previews with unchanged bytes include a container-relative
offset and size. Seekable inputs can skip the sensor data. Register
`cameraraw.Adapter{Family: "3fr"}` when recognition requires a family hint.
See the [supported Camera RAW layouts](#camera-raw-preview-import).

**Gaming and GPU textures**

```sh
picsetgo -metadata texture.vtf
picsetgo -metadata-json atlas.tpl
picsetgo -metadata-json formats/basis/testdata/uastc.basis
```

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

The HEIF adapter reads XMP and EXIF items linked to the primary picture and
prefers XMP when both standards supply a field. It exposes the original item
bytes and associated ICC profiles in `Native`. Reported dimensions come from
the primary item's spatial extent before rotation or cropping. The `heif`
registry key accepts generic HEIF and HEIC brands.

Edits synchronize existing copies of the changed field and preserve encoded
image items, including alpha and auxiliary images. Image sequences, indexed
media, unsupported item locations and edits to metadata shared with a
secondary image return an error. Rewrites append an updated item index and
metadata payloads to preserve the original media offsets. Each edit can
increase file size and move the active index farther from the start of the file.
Removing a field removes it from the active metadata. Earlier bytes can still
be recovered from the output, so this operation is unsuitable for privacy
redaction. EXIF, XMP and ICC data have a combined 16 MiB limit.
[AVIF specification](https://aomediacodec.github.io/av1-avif/latest-approved.html) ·
[HEIF specification](https://www.iso.org/standard/87576.html)

JPEG XL inspection reads the original ICC profile from the codestream before
frame decoding. It prefers XMP to EXIF for descriptive fields and edits
existing copies of each changed field. Rewrites preserve the stored codestream,
its fragmentation and other container boxes. Brotli-compressed EXIF, XML and
JUMBF are exposed as decompressed payloads in `Native`. Changed packets are
written as ordinary boxes. Edits that could affect opaque XML metadata or
JPEG bitstream reconstruction return an error. The combined metadata limit is
16 MiB. [JPEG XL file format](https://www.iso.org/standard/91379.html) ·
[Go Brotli decoder](https://github.com/andybalholm/brotli) ·
[Brotli license](internal/gojxl/LICENSE.brotli)

JP2 inspection checks the image header against the first codestream's
SIZ marker. Reads prefer XMP to EXIF for descriptive fields. Edits synchronize
existing copies in these two standards. Rewrites preserve ICC profiles,
other metadata boxes and all stored codestreams. The adapter limits native
metadata to 16 MiB and restricts editing to JP2 without indexes or
integrity extensions. [JPEG 2000 core coding system](https://www.itu.int/rec/T-REC-T.800) ·
[Adobe XMP storage specification](https://dl.photoprism.app/pdf/specifications/20120101-Adobe_XMP_Specification_Part_3.pdf)

JPEG XR reads prefer XMP when both sources supply a field, and edits
update existing copies of the changed field. EXIF and GPS directory blocks
and their referenced values retain the original file offsets in `Native`.
Rewrites append updated image directories. The stored image and alpha
codestreams retain their original bytes and positions, and opaque data stays
in place. Repeated edits can increase file size. Old metadata can still be
recovered from the output, so use a separate redaction process for privacy
removal. JPEG XR inspection limits native metadata to 16 MiB per image.
[JPEG XR tag-based file format](https://www.itu.int/rec/T-REC-T.832)

The adapters buffer up to 512 MiB of input and validate container structure
for rewrites. PNG additionally verifies chunk CRCs and bounds decompressed
text. Pixel payloads pass through verbatim. See the [PNG specification](https://www.w3.org/TR/png-3/),
[XMP specifications](https://developer.adobe.com/xmp/docs/xmp-specifications/) and
[JPEG marker syntax](https://www.w3.org/Graphics/JPEG/itu-t81.pdf).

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

Adapters advertise operations per field. This PNG patch sets an empty title,
appends an author and removes the comment field. Supply the original stream
positioned at the start and a separate output writer.

```go
patch := metadata.Patch{
    {Op: metadata.Set, Field: metadata.Title, Values: []string{""}},
    {Op: metadata.Add, Field: metadata.Authors, Values: []string{"Ada"}},
    {Op: metadata.Remove, Field: metadata.Comments},
}
err := registry.Update(ctx, "png", src, dst, patch)
```

`Update` checks the whole patch before passing the source and destination
streams to the writer. Use a separate destination and discard partial output
if writing fails. Callers can distinguish unsupported operations and invalid
patches with `errors.Is`.

### Go `image` compatibility

`*picsetgo.Image` implements `image.Image` directly. Its `Bounds`, `At` and
`ColorModel` methods delegate to the contained image without converting pixels,
palettes, alpha or channel precision. Existing fields and APIs remain available:

```go
img, err := picsetgo.Decode(data) // existing []byte API
if err != nil {
    panic(err)
}
err = png.Encode(writer, img) // use the Picsetgo result directly
```

Use `picsetgo.DecodeReader(reader)` for a file, HTTP body or other `io.Reader`.
Format signatures take precedence over raw screen heuristics. The returned
`*picsetgo.Image` includes metadata, animation frames and warnings. DDS uses
incremental decoding through this API. The caller owns the reader. `Decode`,
`DecodeReader`, `DecodeFile` and Picsetgo's format-specific `Decode(io.Reader)`
functions accept up to 512 MiB of encoded input. A forward-only stream may be
read one byte past the limit to detect overflow and return
`picsetgo.ErrInputTooLarge`.

To enable the additional formats for Go's `image.Decode` and
`image.DecodeConfig`, replace the `formats/all` side-effect import with:

```go
import (
    "image"

    _ "github.com/rabenauge/picsetgo/formats/stdimage"
)
```

Then use the standard entry points:

```go
img, format, err := image.Decode(reader)
// Or inspect a separate reader before decoding:
config, format, err := image.DecodeConfig(headerReader)
```

`formats/stdimage` also enables all bundled decoders in Picsetgo's own
registry. Its additional standard registrations are ANI, ASTC, Basis Universal, BLP, BMP, DDS, Farbfeld, GIM, GVR, ICNS,
JPEG XL, JPEG XR, KTX1, KTX2, QOI, NetPBM (P1–P7 and PFM), OpenEXR, PKM, PVR,
Radiance HDR, SGI RGB, Softimage PIC, Sun Raster, TEX0, PlayStation TIM/TIM2, TPL, VTF, XVR and
IFF ILBM/PBM/ACBM/ANIM. The existing
`formats/all` import does not add these standard registrations. The PSD/PSB package registers its own standard Go decoder. JPEG, PNG, GIF, TIFF and
WebP keep their Go decoders and their Picsetgo adapters; the bridge does not
register competing implementations for them. As with any Go image codec,
an already registered matching decoder takes precedence.

For the additional Picsetgo codecs, `image.Decode` returns `*picsetgo.Image`
through the `image.Image` interface. Its image methods expose the same primary
image as the existing API; callers can type-assert the wrapper to inspect
`Frames`, `Meta` or `Warnings`. For GIF, TIFF and WebP, use
`picsetgo.DecodeReader` when those Picsetgo fields or compatibility handling are
needed. The standard format name for NetPBM is `netpbm`; the wrapper's `Format`
identifies the decoded variant as `pbm`, `pgm`, `ppm`, `pam` or `pfm`.

Configuration callbacks inspect headers and required palettes without decoding
or allocating image pixels. IFF may skip raster chunks on a sequential reader
to discover later metadata. Configuration reads consume input; open a new
reader or seek back before decoding the same image. Successful header
inspection does not guarantee that the raster or later animation frames are
valid.

PAM configuration inspection limits individual header lines to 64 KiB and
the complete header to 1 MiB. IFF palette storage uses the existing shared
byte limit, accounting for the in-memory palette representation. The existing
byte decoders retain their behavior.

Every individual format package also exposes `Decode(io.Reader)
(image.Image, error)`, so formats without a reliable prefix remain usable
explicitly:

```go
import "github.com/rabenauge/picsetgo/formats/tga"

img, err := tga.Decode(reader)
```

Raw screen formats, TGA, PCX and other heuristic formats are not automatically
registered with `image`. HEIC container detection, Amiga icon discovery and
ICO's selection of a usable image also remain available through Picsetgo or
explicit reader decoders. No catch-all standard decoder is installed.

### AVIF decoding

AVIF decoding works in the default build, including `CGO_ENABLED=0`, through
[gav1d](https://github.com/gen2brain/gav1d) v0.4.1, a pure-Go port of
[dav1d](https://code.videolan.org/videolan/dav1d). Import `formats/all` or
`formats/avif` as usual. No native library or build tag is required:

```bash
go build -o picsetgo ./cmd/picsetgo
./picsetgo -o output.png input.avif
```

Picsetgo decodes the primary still image, preserves alpha and 8/10/12-bit
precision, and applies container crop, rotation and mirroring. Metadata reports
the final dimensions. Allocation checks reserve eight bytes per pixel for
high-bit-depth output, limiting AVIF to 67,108,864 pixels (512 MiB of RGBA16).
The same pixel limit applies to coded frames and assembled grids. Animation,
HDR rendering, application-level ICC color management and EXIF/XMP extraction
are not exposed by this adapter.

Importing gav1d also registers AVIF major-brand signatures with Go's `image`
package. Use Picsetgo's API or `formats/avif.Decode` for Picsetgo metadata,
limits, automatic transforms and premultiplied-alpha correction; direct
`image.Decode` uses gav1d's defaults.
For per-call limits and metadata queries, see
[Primary-image metadata and caller decode limits](#primary-image-metadata-and-caller-decode-limits).

Source and license: gav1d is BSD-2-Clause; its
[COPYING](https://github.com/gen2brain/gav1d/blob/v0.4.1/COPYING) credits VideoLAN,
the dav1d authors and the Alliance for Open Media (the encoder uses a port of
libaom's forward transform). A copy is included in
[docs/licenses/gav1d-COPYING](docs/licenses/gav1d-COPYING) for redistribution.
See also the upstream [AV1 patent license](https://github.com/gen2brain/gav1d/blob/v0.4.1/PATENTS).

### JPEG 2000

Import `formats/jpeg2000` or `formats/all` to register the pure-Go JP2 and J2K
decoders and encoders. Picsetgo detects the input by signature. Select the
output by extension or pass `jp2` or `j2k` to `-format` or `picsetgo.Encode`.

```sh
go run ./cmd/picsetgo -o preview.png testimgs/jpeg2000/rgba.jp2
go run ./cmd/picsetgo -o converted.jp2 input.png
go run ./cmd/picsetgo -o converted.j2k input.png
```

Import supports unsigned samples with a common precision of 1–16 bits per
channel. JP2 supports grayscale, sRGB and sYCC with optional alpha. Component
sampling is reconstructed before full-range sYCC conversion. Palette and custom
channel mappings and ICC profiles remain unsupported. Raw J2K has no color
labels. Normal decoding preserves the gray, gray with alpha, RGB or RGBA
interpretation. Use `jpeg2000.DecodeCodestream(data, jpeg2000.YCbCr)` or
`jpeg2000.RGB` to choose explicitly. The preview API assumes sYCC only for
three-component raw streams with full-size luma and matching 4:2:0 or 4:2:2
chroma. This is a heuristic. Full-resolution unlabelled YCbCr requires an
explicit choice.
Export uses reversible compression and writes 8- or 16-bit grayscale or RGBA.
JP2 output labels its alpha channel for other readers.

PicSetGo serializes plane reconstruction across containers to avoid incorrect
pixels during concurrent HTJ2K decoding with `go-jpeg2000 v1.5.12`. Direct
calls into the dependency are outside this lock. See the
[concurrency tests and release follow-up](docs/testing.md#jpeg-2000).

Picsetgo uses [go-jpeg2000 v1.5.12](https://github.com/mrjoshuak/go-jpeg2000/tree/v1.5.12)
under the [Apache-2.0 license](docs/licenses/go-jpeg2000-LICENSE).
[JPEG 2000 Part 1](https://jpeg.org/jpeg2000/) defines the codestream and JP2 file format.
The [test images](testimgs/jpeg2000/) are synthetic fixtures encoded with
[Pillow](https://pillow.readthedocs.io/en/stable/handbook/image-file-formats.html#jpeg-2000)
using [OpenJPEG](https://www.openjpeg.org/).

### JPEG XL import

Import `formats/jpegxl` or `formats/all` to decode `.jxl` files through
Picsetgo. Import `formats/stdimage` to use `image.Decode` and
`image.DecodeConfig` under the name `jpegxl`. Both the raw codestream and the
JPEG XL box container are recognized by signature. The decoder uses the
Pure Go portions of gojxl v0.2.0 and works with `CGO_ENABLED=0`.
[Source and licenses](internal/gojxl/README.md)

The decoder returns the first displayed frame, including for animated
inputs. It handles Modular and VarDCT, 8- and 16-bit output, straight and
premultiplied alpha, and the codestream's orientation. Rotated grayscale
retains its grayscale image type. When source color conversion is supported,
unassociated integer samples are rendered to sRGB. Associated samples retain
their decoded color space. If the result needs an ICC profile, the metadata
reports the profile size and the decoder adds a warning. Floating-point
samples are clipped to the normalized range and quantized to 16 bits.

`DecodeConfig` reads the codestream header to return oriented dimensions and
the output color model. The decoder uses the shared 512 MiB input limit and
100-million-pixel limit. Per-image and per-frame checks also budget major
work buffers and limit the number of frames processed to find the first
displayed one. The decoder bounds the header probe to 1 MiB of codestream
data. [JPEG XL testing](docs/testing.md#jpeg-xl)

### JPEG XR import

Import `formats/jpegxr` or `formats/all` to decode the first image in a
JPEG XR, HD Photo or Windows Media Photo file. Picsetgo detects the Annex A
container signature for `.jxr`, `.wdp` and `.hdp`. Import `formats/stdimage`
to use the format name `jpegxr` with Go's `image.Decode` and
`image.DecodeConfig`. The decoder is Pure Go and is available with
`CGO_ENABLED=0` on Linux, FreeBSD, macOS and Windows.

| Source samples | Decoded image |
| --- | --- |
| 1-bit or 8-bit grayscale | `*image.Gray` |
| 16-bit unsigned grayscale | `*image.Gray16` |
| 8-bit RGB/BGR, RGBX or straight RGBA/BGRA | `*image.NRGBA` |
| 16-bit unsigned RGB or straight RGBA | `*image.NRGBA64` |
| Premultiplied 8-bit or 16-bit RGBA/BGRA | `*image.RGBA` or `*image.RGBA64` |
| 8-bit CMYK | `*image.CMYK` |
| HALF or FLOAT grayscale, RGB and RGBA | `*jpegxr.FloatImage` |

Supported modes include lossless and lossy coding, spatial and frequency
packet layouts, overlap modes 0–2, soft and hard tiles, YUV 4:4:4, 4:2:2
and 4:2:0, embedded and separate alpha, whole-frame and local quantizers,
and omitted or trimmed subbands. The first IFD determines presentation
orientation. The header-only configuration path reads the IFD and pixel
GUID. On forward-only readers, backward metadata offsets must point into
the first MiB. The format-specific `DecodeConfig` can also use a seekable
reader. Decode validates the declared ranges against the file size and
exposes dimensions, source depth, alpha, orientation, tile grid, layout
and band presence in `Meta`. Associated integer RGB samples are capped at
their alpha to satisfy the Go RGBA model when lossy reconstruction overshoots.

`decoded.Image.(*jpegxr.FloatImage)` exposes native `Pix` samples,
`NativeRGBAFloat32At` and the alpha association. HALF expands exactly to
float32 and FLOAT retains the precision coded in the file.
`RGBAFloat32At` returns premultiplied samples for consumers using the
same structural interface as OpenEXR. The `image.Image` view and PNG
export produce a 16-bit Reinhard-tonemapped SDR preview. The preview
assumes linear sRGB/Rec.709 primaries and ignores embedded color profiles.

Bare codestreams,
ISO box-based or motion JPEG XR, tile stretching, packed RGB 555/565/101010,
RGBE, signed/fixed-point samples, CMYK at other depths, CMYK with alpha,
standalone YCC output and general N-component pixel formats remain
unsupported. Separate alpha uses the single-plane form emitted by jxrlib
and the T.835 reference encoder. JPEG XR export is outside the decoder's
scope. The shared 100-million-pixel and 512 MiB input limits apply. A 512 MiB
budget combines the encoded file, output rasters and major work buffers.
The decoder allows up to 262,144 tile packets and uses full-frame
coefficient planes at native channel resolution.

The container and codec follow [ITU-T T.832](https://www.itu.int/rec/T-REC-T.832-201906-I/en).
Tables and algorithms adapted from the Microsoft reference implementation
retain its copyright and BSD-2-Clause terms. [jxrlib](https://github.com/mircomir/jxrlib),
[license](formats/jpegxr/LICENSE.jxrlib).

See [JPEG XR testing](docs/testing.md#jpeg-xr) for exact reference comparisons,
fuzz targets and benchmarks.

### Camera RAW Preview Import

Picsetgo opens the largest usable **embedded camera preview** for conversion or display. The camera or DNG writer supplies the color rendering. The Go API can select a smaller stored thumbnail without decompressing the larger image.

| Camera family | Preview layouts |
| --- | --- |
| Adobe DNG, Canon CR2 | Rendered TIFF directories and independently decodable JPEG previews. Sensor strips, CFA/LinearRaw directories and DNG auxiliary images are excluded. |
| Nikon NEF/NRW, Sony ARW/SR2/SRF, Pentax PEF, Olympus ORF, Panasonic RW2, Leica RWL, Samsung SRW, Epson ERF | TIFF previews and verified vendor-specific JPEG fields, including Nikon PreviewIFD, Olympus CameraSettings, Panasonic JpgFromRaw and Epson R-D1 previews. |
| Canon CR3 | Canon THMB, PRVW and a single-sample, single-chunk embedded JPEG still track. Burst and HDR/HEVC track decoding is outside the supported layouts. |
| Fujifilm RAF | JPEG section named in the RAF header and its EXIF JPEG thumbnail when present. |
| Phase One IIQ, Mamiya MEF | Rendered TIFF RGB directories or embedded JPEGs where present. |
| Hasselblad 3FR | Explicit Go import using the `3fr` family hint. Its TIFF layout can also occur in Hasselblad FFF files. |

Detection uses the file contents. A camera name, file extension or ordinary EXIF thumbnail alone is insufficient to identify a TIFF as RAW. Nikon files with verified RAW structure and an ambiguous model can use the explicit `nef` or `nrw` hint. The precise combinations of camera, preview type, dimensions and reference pixels tested are in the [camera fixture manifest](testimgs/cameraraw/references.json).

```sh
picsetgo -o preview.png photo.cr3
picsetgo -info-json photo.dng
make build FORMATS=cameraraw
```

For file previews in a Go application, an open file can be passed directly to the decoder. This example selects a stored preview to fit a 256 × 256 display area. The caller can scale the returned image to its final display size.

```go
import "github.com/rabenauge/picsetgo/formats/cameraraw"

preview, err := cameraraw.DecodeThumbnailSize(ctx, file, 256, 256)
```

- `DecodeContext(ctx, r)` returns a `*picsetgo.Image` with the largest valid preview. `DecodeThumbnail(r)` returns the smallest. A damaged candidate may produce a warning and a fallback to another embedded image. Use `errors.Is(err, cameraraw.ErrNoPreview)` to identify a recognized file without a usable preview.
- `DecodeConfig(r)` and `DecodeMetadata(r)` inspect headers without decompressing the raster. Config reports the preferred header's dimensions. A failure later in the compressed pixel data can cause full decode to select a different size. Each call starts at the reader's current position.
- `InspectMetadata(ctx, r, family)` also reports the headers of all available previews and any inspection warnings. Pass an empty family for automatic recognition.
- For an ambiguous camera family, use `DecodeFormat(ctx, r, "3fr")`, `DecodeMetadataFormat(ctx, r, "3fr")`, or `DecodeThumbnailFormat(ctx, r, "3fr", 256, 256)`. A zero-by-zero target on the latter selects the smallest available image.
- `Image.Format` is `cameraraw`. Metadata includes `rawFormat`, `embeddedPreview`, `previewSource` and `previewEncoding`. `sensorWidth/Height` refer to documented sensor values when available. `previewWidth/Height` describe the stored preview. `width/height` and `Bounds()` describe the returned pixels. Available capture fields include camera, lens, ISO, exposure, aperture, focal length and time. Bounded EXIF, ICC, IPTC and XMP blocks use the same keys as PSD.
- Pixel coordinates retain the stored orientation. A Mamiya ZD portrait preview, for example, can already be portrait-shaped while carrying orientation 6. A camera's orientation and its embedded JPEG's orientation can differ. The API exposes `orientation` and, when available, `previewOrientation`. The importer performs no additional rotation, mirroring or ICC transform.
- Native seekable inputs skip sensor payloads. Pipes use the existing bounded buffering path. The file limit is 512 MiB natively and 64 MiB in the browser converter. Go callers can use Picsetgo detection or the format package directly. The package does not register a shared TIFF signature as RAW with Go's `image.Decode`.

### EPS preview import

PicSetGo opens the **embedded raster preview** at its stored pixel dimensions.
The CLI, Go API and WebAssembly converter all use the same pure Go decoder.
The preview may be small or monochrome even when the artwork is in color.
PicSetGo never executes PostScript or renders the vector artwork.

- Binary DOS EPS files can contain a TIFF preview. PicSetGo reads its first page.
- Text EPS files can contain an EPSI preview between `%%BeginPreview:` and
  `%%EndPreview`. PicSetGo supports 1, 2, 4 and 8 bits per pixel and returns
  8-bit grayscale. It also checks for EPSI in a DOS EPS without a TIFF section.

```sh
picsetgo -info-json drawing.eps
picsetgo -o preview.png drawing.eps
make wasm FORMATS=eps
```

In Go, import `formats/eps` or `formats/all` and call `picsetgo.DecodeFile`,
or use `eps.Decode(r)` directly. `eps.DecodeConfig(r)` reports the preview's
dimensions and color model. The decoded image has format `eps`, with
`Meta["embeddedPreview"]` set to `true` and `Meta["previewEncoding"]` set to
`tiff` or `epsi`. For EPSI, `Meta["bitsPerPixel"]` gives the stored depth.

Use `errors.Is(err, eps.ErrNoPreview)` to detect a missing preview or a file
with only a WMF or PICT preview. In that case, save the EPS with a TIFF or
EPSI preview in the source application. Damaged preview data returns a decode error.

### Photoshop import

Picsetgo reads the full-resolution saved composite in PSD (version 1) and PSB
(version 2). Enable **Maximize Compatibility** in Photoshop when saving a layered
document. `formats/psd` registers the `8BPS` signature with Picsetgo and Go's
`image.Decode` and `image.DecodeConfig`. Importing `formats/all` or
`formats/stdimage` includes the same decoder. Use `make build FORMATS=psd`
for a selective CLI. The browser converter and the Wails image service use the
same registry. CLI and browser metadata report the format as `psd` for both
extensions and give the container version separately.

```sh
picsetgo -o preview.png document.psd
picsetgo -o preview.png document.psb
picsetgo -o image.tiff document.psd
picsetgo -o image.exr hdr.psd
picsetgo -o image.hdr hdr.psd
picsetgo -o image.xyze hdr.psd
picsetgo -info-json document.psd
picsetgo -preview document.psd
```

| Color mode | Bits per channel | Decoded picture |
| --- | --- | --- |
| Bitmap | 1 | Black and white, including partial final bytes in each row |
| Grayscale | 8, 16, 32 | Native integer gray or linear float, with optional transparency |
| Indexed | 8 | Planar 256-entry palette, including a declared transparent index |
| RGB | 8, 16, 32 | Straight RGB with optional transparency, or native linear float |
| CMYK | 8, 16 | Inverted ink channels. Opaque 8-bit output retains CMYK. RGB conversion uses a profile-free approximation |
| Lab | 8, 16 | D50 Lab converted to sRGB, at the input precision |
| Duotone | 8 | Grayscale plate preview with a warning about omitted ink colors and curves |

Raw, PackBits RLE and ZIP work at all supported depths. ZIP prediction works
at 8, 16 and 32 bits. The decoder uses merged-transparency markers, signed layer
counts and alpha identifiers to distinguish transparency from spot or mask
channels. It removes the Photoshop white matte for RGB and grayscale at partial
coverage. At zero coverage the stored color is available, and the original
foreground under the matte is indeterminate.

For HDR, the underlying `*psd.FloatImage` exposes the original samples through
`NativeRGBAFloat32At` and straight scene-linear color through `RGBAFloat32At`.
This retains negative values, highlights above 1 and IEEE non-finite samples.
The standard image view is a 16-bit Reinhard-tonemapped sRGB preview assuming
linear Rec.709 primaries. OpenEXR and Radiance exports use the native HDR path.
RGBE and XYZE have their existing shared-exponent, nonnegative range and alpha
limitations. Embedded ICC profiles are retained as bytes. The decoder reports
when it uses its default color interpretation without applying the profile.

For fast previews use `psd.DecodeThumbnail(r)`. It reads embedded JPEG or
padded RGB/BGR previews (resource IDs 1033 and 1036) and stops before the layer
section. It selects the largest usable candidate and prefers the newer ID at
equal size. Use `errors.Is(err, psd.ErrNoThumbnail)` to decide whether to reopen
or rewind the source and call `psd.Decode` for a full-size fallback. When every embedded preview is invalid, extraction reports a decoding error. A full-size decode requires a usable
composite and a document declaring its absence returns `psd.ErrNoComposite`.

`psd.DecodeMetadata(r)` returns document and resource metadata without decoding
pixels. Available fields include version, dimensions, bit depth, color mode,
channels, compression ID, layer count, transparency and thumbnail information,
DPI, and original ICC, EXIF, XMP and IPTC payloads. `hasRealMergedData` is the
writer's declaration when present. A successful full decode sets `hasComposite`
after reading the raster. Use `psd.DecodeContext(ctx, r)` for a cancellable
composite decode. The reader belongs to the caller. Seekable inputs skip layer
payloads by offset and pipes skip them in bounded chunks.

Native input and the estimated composite working set are each limited to
512 MiB. Further limits include 100 million pixels, 56 channels, 30,000 pixels
per side for PSD and 300,000 for PSB. The browser bridge accepts up to 64 MiB
per input. Optional metadata retention is limited to 16 MiB per document.
An embedded preview is limited to 8 MiB of payload, 4,096 pixels per side and
1,048,576 pixels in total. Across candidate previews the extractor caps work
at 64 attempts, 4,194,304 pixels and 32 MiB of payload. Resource and global
layer tag counts are each limited to 65,536. Multichannel color, editable layers and Photoshop
export are unsupported. Layer extraction, masks, blending and smart objects
are outside the composite importer. See [PSD tests and measurements](docs/testing.md#photoshop-psd-and-psb).

### Krita import

Import `formats/krita` or `formats/all` to read a `.kra` document as a single
raster image. The Pure Go decoder reads Krita's saved `mergedimage.png` from
the ZIP archive. The output is a flattened snapshot that preserves the alpha
and sample depth present in that PNG. The `.krz` format omits the required
canvas entry. [Krita file format documentation](https://docs.krita.org/en/general_concepts/file_formats/file_kra.html)

`krita.DecodeConfig` reports the dimensions and color model of the saved canvas.
Picsetgo registers the format as `krita`. The CLI can export the canvas to PNG.
For seekable inputs, Picsetgo uses the ZIP directory to access the document
identification and saved canvas directly. Forward-only readers buffer the
archive to access its directory.

```sh
./picsetgo -o canvas.png document.kra
```

### OpenRaster import and export

Picsetgo reads and writes OpenRaster (`.ora`) in Pure Go. Converting a
raster-layer document back to OpenRaster keeps its layers, groups, names,
offsets, opacity, visibility, blend mode settings and 8- or 16-bit image
data with alpha. Exporting an ordinary image creates one editable layer.
OpenRaster exports include the rendered canvas and a thumbnail.

```sh
picsetgo -o preview.png artwork.ora
picsetgo -o new-artwork.ora drawing.png
picsetgo -o copy.ora artwork.ora
```

For PNG output Picsetgo uses the saved canvas. For older archives without a
saved canvas it can compose normal alpha-blended raster layers.
Documents with vector, text or filter layers can be viewed through their saved
canvas. Editable OpenRaster export supports raster layers and groups.
PNG color profiles are discarded when re-encoding image data.

Import `formats/openraster` or `formats/all` to register the codec as
`openraster`. In Go, the decoded `*openraster.Document` is stored in the
image's `Hardware` field and the rendered canvas in `Image`. Update the
canvas as well when editing a layer programmatically.

### OpenEXR import

Import `formats/openexr` or `formats/all` to read `.exr` files, including with
`CGO_ENABLED=0` and WebAssembly. The decoder works entirely in memory, without
filesystem access or temporary files. `formats/stdimage` also registers it
with Go's `image.Decode` and `image.DecodeConfig`. CLI example:

```sh
./picsetgo -o preview.png input.exr
```

Single-part scanline and tiled images support NONE, RLE, ZIPS, ZIP, PIZ, PXR24,
B44/B44A and DWAA/DWAB compression. The highest-resolution tile level is imported.
RGB(A) or luminance Y(A) channels must be HALF or FLOAT; a single named color
layer is accepted when unprefixed channels are absent. Additional channels are
ignored with a warning. Deep/multipart images, subsampling, YC chroma channels,
UINT color channels, ambiguous color layers and HTJ2K compression are unsupported.

`decoded.Image.(*openexr.FloatImage)` exposes native linear, premultiplied
`R`, `G`, `B`, `A` float32 planes and `RGBAFloat32At`. HALF values convert exactly;
negative, non-finite and above-one HDR samples are retained. `A == nil` means
opaque; luminance images share their R/G/B slice. Bounds start at `(0,0)`;
original data/display windows and channel/compression details remain in `Meta`.

The standard `image.Image` view and PNG export are **SDR previews**: unpremultiply,
map negative/non-finite colors to zero, apply luminance Reinhard tone mapping,
then the sRGB transfer function. Alpha is clamped to `[0,1]`; non-finite alpha
becomes zero. A warning identifies this conversion. Chromaticities/ICC color
management and exposure controls are not applied; preview primaries assume
linear sRGB/Rec.709. Raw HDR planes remain unchanged.

Input and decoded source-plus-output pixel storage are each limited to 512 MiB;
headers to 1 MiB, channels to 64, and dimensions to 65,536 per axis, subject to
the shared 100-million-pixel limit. Codec scratch memory is additional.

Sources: container parsing follows the [OpenEXR file layout](https://openexr.com/en/latest/OpenEXRFileLayout.html).
The decoder uses the portable compression and HALF conversion packages from
[go-openexr v1.4.38](https://github.com/mrjoshuak/go-openexr/tree/v1.4.38)
(Apache-2.0).

### OpenEXR export

```sh
picsetgo -o output.exr input.png
```

Export writes single-part FLOAT scanlines with lossless ZIP compression.
It keeps decoded OpenEXR RGB(A) or Y(A) sample values and valid data and
display windows. DDS, KTX1, KTX2, PowerVR v3 and VTF export native linear
BC6H samples, including negative values in signed textures and values above one. Swizzled KTX2 alpha is applied to the
RGB channels for OpenEXR. Standard sRGB images are converted to linear RGB
with associated alpha. Native builds use the go-openexr writer. WebAssembly
uses the same ZIP compressor with portable scanline framing.
[LICENSE](docs/licenses/go-openexr-LICENSE) and
[NOTICE](docs/licenses/go-openexr-NOTICE) are included, along with the dependency
licenses for [klauspost/compress](docs/licenses/compress-LICENSE) (BSD-3-Clause
and bundled notices) and [go-jpeg2000](docs/licenses/go-jpeg2000-LICENSE)
(Apache-2.0). Fixture provenance is in [testimgs/openexr](testimgs/openexr/README.md).

### Radiance HDR import and export

```sh
picsetgo -o preview.png environment.hdr
picsetgo -o environment.exr environment.hdr
picsetgo -o environment.hdr environment.exr
picsetgo -o environment.xyze environment.hdr
```

The Pure Go decoder reads RGBE and XYZE with all eight orientations and
uncompressed, legacy pixel-RLE and component-RLE scanlines. It retains
`EXPOSURE`, `COLORCORR`, `PRIMARIES` and `PIXASPECT`, including cumulative
factors. `*radiance.HDRImage.NativeAt` returns the stored linear RGB or CIE XYZ
values. `RGBAFloat32At` returns scene-linear sRGB after undoing exposure and
color correction. The `image.Image` view uses a 16-bit Reinhard-tonemapped
sRGB preview. HDR exports use the linear samples.

Import `formats/radiance` or `formats/all` for the Go API. Use `radiance` for
RGBE and `xyze` for XYZE in the shared export API, CLI format flag or browser
format menu. Export writes top-down rows and uses component RLE for widths
from 8 to 32767 pixels. Exporting a Radiance image in its original encoding
preserves the stored samples. RGBE and XYZE use a shared exponent for three
nonnegative components. Exports composite transparency against black in
linear light, clip negative components and quantize converted values.

### Optional HEIC decoding

HEIC uses [libheif](https://github.com/strukturag/libheif) >= 1.16 with a HEVC
decoder plugin. Install the development headers, a C compiler and `pkg-config`,
and enable the native backend with `-tags libheif`. On Debian 13:

```bash
sudo apt install build-essential pkg-config libheif-dev libheif-plugin-libde265
CGO_ENABLED=1 go test -tags libheif ./...
CGO_ENABLED=1 go build -tags libheif -o picsetgo ./cmd/picsetgo
./picsetgo -o output.png input.heic
```

On macOS, `brew install libheif pkg-config` provides the library and build
metadata. Other platforms need equivalent headers, libraries and codec support.
Dependent applications import `formats/all` or `formats/heic` and build with
`-tags libheif`. Native distributions need the shared library and codec plugin.
Without this backend (including `CGO_ENABLED=0`), HEIC remains recognized but
returns an error explaining the required setup.

The native HEIC decoder reads the primary still image, preserves transparency
and applies crop, rotation and mirroring. Output is 8-bit RGB with straight
alpha; higher bit depths are reduced with a warning. Animation, HDR rendering,
application-level ICC color management and EXIF/XMP extraction are not included.
Generic HEIF files need a HEVC brand to be recognized as HEIC. The decoder caps
image area at 100 million pixels and retains libheif's other limits; native
memory limits are also tightened on libheif 1.20 and newer.

### Primary-image metadata and caller decode limits

AVIF and HEIC expose `DecodeConfig(io.Reader) (image.Config, error)` and
`Decoder.DecodeConfig([]byte, *DecodeOptions)`. Config reads container metadata
without decoding pixels; its reader adapter buffers encoded input within the
existing 512 MiB limit and leaves the reader owned by the caller. AVIF reports
coded primary dimensions before crop/rotation/mirror, following gav1d; HEIC
reports the transformed native handle dimensions. Do not assume both config
results have the same transform policy as the decoded output.

`Decoder.DecodeWithOptions([]byte, *DecodeOptions)` preserves the normal result
and alpha/orientation behavior while tightening limits. Nil options or zero
fields retain defaults; negative fields reject, and larger values cannot loosen
the library defaults. Existing Decode and reader entry points remain compatible.

```go
config, err := avif.DecodeConfig(reader)
// Handle err before using config.Width and config.Height.
img, err := (avif.Decoder{}).DecodeWithOptions(data, &avif.DecodeOptions{
    MaxWidth: 2048, MaxHeight: 2048, MaxPixels: 2048 * 2048,
    MaxDecodedBytes: 32 << 20,
})
```

AVIF uses the standard pure-Go gav1d backend. MaxWidth/MaxHeight constrain both
signalled coded primary dimensions and returned transformed output. MaxPixels
also constrains actual AV1 frame and grid allocations. MaxDecodedBytes uses a
conservative eight bytes per pixel even for 8-bit headers and also tightens the
codec pixel cap. This is a **per-frame/raster allowance**, not total parser,
reference-frame, alpha, conversion or process memory. Metadata-only Config does
not require capacity for the future decoded raster. No total-memory guarantee
is offered for AVIF.

HEIC DecodeOptions has MaxWidth, MaxHeight, MaxPixels and MaxMemoryBytes.
MaxPixels additionally checks the underlying coded image behind a crop.
MaxMemoryBytes limits libheif-managed blocks/total memory and requires libheif
>= 1.20 when explicitly set. Codec-private workspace and the C-owned encoded
snapshot are outside that cap. Default Decode retains the >= 1.16 build floor.

### Basic usage

Install the tagged release from another Go module.

```bash
go get github.com/rabenauge/picsetgo@v0.6.2
```

Go records `v0.6.2` in the consuming module's `go.mod`. The Git tag `v0.6.2`
sets the release version. The `go` directive in this module's `go.mod` specifies
the minimum Go version.

```go
package main

import (
    "os"

    "github.com/rabenauge/picsetgo"
    _ "github.com/rabenauge/picsetgo/formats/all"
)

func main() {
    img, err := picsetgo.DecodeFile("input.iff")
    if err != nil {
        panic(err)
    }

    pngBytes, err := picsetgo.EncodePNG(img)
    if err != nil {
        panic(err)
    }

    if err := os.WriteFile("output.png", pngBytes, 0644); err != nil {
        panic(err)
    }
}
```

For GIF output, including animated GIF when a decoder exposes frames:

```go
gifBytes, err := picsetgo.EncodeGIF(img)
```

### Shared export API

Drawing applications can export a newly created canvas without loading a file
or calling `Decode` first. Wrap any Go `image.Image` as
`&picsetgo.Image{Image: canvas}` and pass it to the export API; source format
and metadata can remain unset.

Use the common API when the output format is selected at runtime:

```go
// writer is an io.Writer owned and closed by the caller.
err := picsetgo.Encode(writer, img, "png", nil)
data, err := picsetgo.EncodeBytes(img, "gif", nil)
url, err := picsetgo.EncodeDataURLAs(img, "png", nil)
```

PNG and GIF are registered automatically, even without importing any decoder
packages. All existing export helpers use this API and retain their defaults.
Format names ignore case and surrounding whitespace. An unknown format returns
an error matching `picsetgo.ErrUnsupportedExportFormat` with `errors.Is`.
Export errors are `*picsetgo.EncodeError`, carrying the selected format and an
underlying cause accessible through `errors.Is`/`errors.As`.

`Encode` writes directly to the supplied writer and does not close it. A failure
may leave partial output there. `EncodeBytes` returns nil bytes on failure;
`EncodeDataURLAs` returns an empty string. Data URLs use the encoder's first
registered MIME type; browser support depends on the chosen format.

Options separate common export behavior from codec-specific settings:

```go
// Also import "image/png".
err := picsetgo.Encode(writer, img, "png", &picsetgo.EncodeOptions{
    Animation: picsetgo.AnimationFirstFrame,
    FormatOptions: &picsetgo.PNGOptions{
        CompressionLevel: png.BestCompression,
    },
})
```

| Animation mode | Behavior |
| --- | --- |
| `AnimationAuto` (default) | Export frames when the encoder supports animation; otherwise export the primary `img.Image`. |
| `AnimationFirstFrame` | Export the primary `img.Image` without animation. |
| `AnimationAllFrames` | Export all frames; fail with `ErrAnimationNotSupported` if frames exist and the encoder cannot animate. Still inputs remain valid. |

Still export keeps the existing raw-frame behavior: partial GIF frames are not
composited onto their logical screen. The source image, frames and metadata are
not modified. The API does not automatically flatten alpha, preserve arbitrary
source metadata or prevent color quantization; these depend on the encoder.

`FormatOptions` is nil for encoder defaults or a typed options value documented
by that encoder. PNG accepts `*picsetgo.PNGOptions` with
`png.DefaultCompression`, `png.NoCompression`, `png.BestSpeed` or
`png.BestCompression`. GIF currently accepts only nil. Unsupported options fail
with `ErrInvalidEncodeOptions`, rather than silently being ignored.

Discover available exports independently of the input decoder registry:

```go
names := picsetgo.RegisteredExportFormats()
infos := picsetgo.RegisteredExportFormatInfos()
info, err := picsetgo.ExportFormat("gif")
info, err = picsetgo.ExportFormatByExtension(".GIF") // also accepts "gif"
```

Each `ExportFormatInfo` includes `FormatInfo` (name, description, extensions,
MIME types), `SupportsAnimation`, `SupportsTransparency`,
`SupportsPartialAlpha`, and `MaxBitDepth` (bits per color channel; zero means
unspecified). These describe encoder limits, not a guarantee of lossless
conversion. GIF, for example, has 8-bit color channels but at most 256 palette
entries per frame. Returned metadata and slices are independent snapshots.

The CLI consumes the same registry for selection, help and default extensions:

```sh
go run ./cmd/picsetgo -export-formats-json
go run ./cmd/picsetgo -animation first -o still.gif input.anim
go run ./cmd/picsetgo -animation all -o animation.gif input.anim
```

`-format` overrides the output extension. Without it, a registered extension
selects its encoder; missing or unknown extensions retain the PNG fallback.
`-animation all -o out.png input.anim` fails rather than discarding animation.
The CLI buffers encoding before writing the target, preserving an existing
file when encoding fails. If the default output name refers to the input file,
use `-o` to choose the destination explicitly. `-formats-json` still lists inputs and takes
precedence over `-export-formats-json`; both listings need no input file and
take precedence over image inspection and export.

### XBM and Apple icons

```sh
picsetgo -o bitmap.xbm source.png
picsetgo -o bitmap.png bitmap.xbm
picsetgo -o app.icns source.png
picsetgo -o app.png app.icns
```

XBM import reads the X11 byte and X10 word layouts, including optional cursor
hotspots, C header guards and integer suffixes such as `0x01U`.
Export writes a 1-bit X11 bitmap and preserves any hotspot coordinates.
It composites transparency over white and maps grayscale values below 128 to black.

ICNS import uses the largest readable icon rendition. It reads embedded PNG
and JPEG 2000 images, ARGB and classic monochrome, indexed and RGB icons with
their transparency masks. Export generates ten
standard and Retina representations, from 16×16 to 1024×1024 pixels, with
8-bit alpha. Each representation fits the source proportionally inside a
square with transparent padding. The two smallest standard slots use ARGB,
and the other slots use PNG. The size set follows [Apple's high-resolution icon guidelines](https://developer.apple.com/library/archive/documentation/GraphicsAnimation/Conceptual/HighResolutionOSX/Optimizing/Optimizing.html).

Import `formats/xbm` or `formats/icns` to enable the individual Go codecs.
With the shared export API, use `"xbm"` or `"icns"` as the format name and pass
nil for the options.

When converting a file to the same format, specify the output path with `-o`.

### JPEG, TIFF and BMP export

```sh
picsetgo -jpeg-quality 90 -o photo.jpg source.png
picsetgo -o archive.tiff source.png
picsetgo -o picture.bmp source.png
```

JPEG writes 8-bit output using Go's JPEG encoder. The default quality is 75.
Choose a value from 1 to 100 with `-jpeg-quality`, or pass
`*image/jpeg.Options` as `EncodeOptions.FormatOptions` in Go.
JPEG and BMP composite transparency over white.
BMP writes uncompressed Windows bitmaps.

TIFF writes one image with lossless Deflate compression, supporting 8- or
16-bit channels and alpha. Pass `*tiff.EncodeOptions` with `Uncompressed: true`
to write an uncompressed TIFF from Go.

### WebP export

WebP preserves 8-bit RGBA samples by default (VP8L). For photos, set
`-webp-quality` from 1 to 100 to use lossy color compression (VP8).
Both modes preserve the alpha channel.

```sh
picsetgo -o sprite.webp sprite.png
picsetgo -webp-quality 85 -o photo.webp photo.jpg
```

In Go, import `github.com/rabenauge/picsetgo/formats/webp` and pass
`&webp.EncodeOptions{Quality: 85}` as `picsetgo.EncodeOptions.FormatOptions`
for lossy output. Omit the options for lossless output. The encoder uses
[go-webp](https://github.com/mayahiro/go-webp) under the [MIT license](docs/licenses/go-webp-LICENSE).

### QOI export

The [QOI encoder](formats/qoi/encoder.go) writes a single image. It preserves
8-bit straight RGB and alpha samples, including RGB values under zero alpha
when the source stores them. Higher precision samples are reduced to eight
bits per channel. QOI uses the sRGB header flag by default and retains the
linear flag when re-encoding a decoded QOI image.

```sh
picsetgo -o image.qoi image.png
picsetgo -format qoi -o converted.qoi image.png
picsetgo -o restored.png image.qoi
```

In Go, import `formats/qoi` or `formats/all` to register the `qoi` encoder.
Use `qoi.Encode(w, img)` for an `image.Image` or
`picsetgo.Encode(w, src, "qoi", nil)` for a `*picsetgo.Image`.
In the [browser converter](docs/wasm.md#export-settings), select **QOI**
under **Save as**. No quality setting is needed.

### Farbfeld export

Farbfeld stores uncompressed red, green, blue and alpha samples as four
16-bit big-endian values per pixel. Picsetgo preserves straight-alpha color
values and expands each 8-bit sample to the full 16-bit range.

```sh
picsetgo -o image.ff image.png
picsetgo -o restored.png image.ff
```

Import `formats/farbfeld` or `formats/all` to register the `farbfeld`
encoder. Use `farbfeld.Encode` to write an `image.Image` directly.

### AVIF export

Import `formats/avif` or `formats/all` to register the gav1d encoder alongside
its decoder. Both work without CGO or native libraries. The CLI selects AVIF
from the output suffix or an explicit format:

```sh
go run ./cmd/picsetgo -o output.avif input.iff
go run ./cmd/picsetgo -format avif input.iff
```

The shared Go API accepts `*avif.EncodeOptions`:

```go
import "github.com/rabenauge/picsetgo/formats/avif"

// img is a *picsetgo.Image, including a newly created canvas.
data, err := picsetgo.EncodeBytes(img, "avif", &picsetgo.EncodeOptions{
    FormatOptions: &avif.EncodeOptions{
        Quality:      75,
        QualityAlpha: 100,
        Speed:        6,
    },
})
```

Nil options (including a typed nil pointer) use quality 60 and speed 6.
`Quality` and `QualityAlpha` accept 1–100; zero selects the default quality or,
for alpha, follows color quality. `Speed` accepts 0–10 (slowest to fastest),
with -1 selecting 6. An explicit zero-valued options struct uses speed 0.
`Threads` is nonnegative; zero uses `GOMAXPROCS`. Invalid types or values return
`ErrInvalidEncodeOptions` before writing output. The CLI uses defaults; custom
codec settings are available through the Go API.

Output is an 8-bit still image with partial-alpha support, using grayscale for
`*image.Gray` and YCbCr 4:2:0 for color. Higher-precision sources are reduced to
8 bits. `Lossless: true` selects the lowest quantizer for color and alpha, but
RGB conversion and chroma subsampling still apply; it does not promise an exact
RGB roundtrip. Use PNG when exact RGB or 16-bit output is required. Source
metadata is not embedded. The common animation modes apply: `auto`/`first`
export the primary image, while `all` rejects animated sources.

Encoding rejects dimensions above 65,536 pixels per axis or the conservative
67,108,864-pixel allocation limit before pixel conversion. Writers remain open,
and errors (including short writes) propagate through `*picsetgo.EncodeError`.
Source and license details are in [AVIF decoding](#avif-decoding).

### C64 Doodle export

Import `formats/doodle` or `formats/all` to enable `picsetgo.Encode` with
format `"doodle"` and the `.dd` output extension. The CLI supports
`-format doodle -o output.dd input.ppm` through the same registry.

Export requires 320×200 opaque pixels matching the Doodle display palette,
with at most two native C64 colors per 8×8 cell. No resizing or quantization
is performed. `FormatOptions` accepts `*picsetgo.C64EncodeOptions` with an
optional sixteen-color `DisplayPalette`; the shared `Background` option is
not applicable to Hires. Decoded Doodle images retain their native indices
when re-encoded with their `Image.Format` intact. Output padding and trailer
bytes are zeroed rather than preserved. Constraint failures expose
`*picsetgo.EncodeValidationError` through the usual `*picsetgo.EncodeError`.

### C64 Koala export

Import `formats/koala` or `formats/all` to enable `picsetgo.Encode` with
format `"koala"` and the `.koa` / `.kla` output extensions. The CLI supports
`-format koala -o output.koa input.ppm` through the same registry.

Export requires 160×200 logical pixels, or 320×200 pixels with identical
horizontal pixel pairs. Pixels must be opaque and exactly match the selected
C64 display palette. Each 4×8 logical cell can use a shared background color
and three local colors. No resizing or color quantization is performed.

`FormatOptions` accepts `*picsetgo.C64EncodeOptions`: `DisplayPalette` supplies
sixteen distinct opaque 8-bit colors, and `Background` optionally selects a
shared native code from 0 to 15. Otherwise, the encoder selects the lowest
background code compatible with all cells. Decoded Koala images retain their
native color codes when re-encoded with their `Image.Format` intact.
Decoded Doodle images also retain their native codes when they satisfy Koala's
horizontal-pair and cell constraints, even though the display palettes differ.
The encoder writes a canonical 10003-byte container with load address `$6000`;
it preserves native pixels rather than the original file's byte layout.

For a roundtrip using the bundled image:

```sh
go run ./cmd/picsetgo -format koala -o /tmp/roundtrip.koa testimgs/koala/rabenauge.koa
go run ./cmd/picsetgo -o /tmp/roundtrip.png /tmp/roundtrip.koa
```

### C64 Art Studio export

Import `formats/artstudio` or `formats/all` to enable `picsetgo.Encode` with
format `"artstudio"` and the `.art` output extension. The CLI supports
`-format artstudio -o output.art input.ppm` through the same registry.

Export requires 320×200 opaque pixels and at most two native C64 colors per
8×8 cell. `FormatOptions` accepts `*picsetgo.C64EncodeOptions` with an optional
sixteen-color `DisplayPalette`. RGB input must match that palette exactly;
there is no resizing or color reduction. The shared `Background` option is
not applicable to Hires. Decoded C64 images retain their native color codes
when their `Image.Format` is preserved and their pixels meet these constraints.

The encoder writes 9009 bytes: load address `$2000`, 8000 bitmap bytes,
1000 screen bytes and a seven-byte zero trailer. The decoder accepts this
container and exposes a copy of its trailer in `Meta["trailer"]`. Export
preserves native pixels, but does not preserve the original trailer or byte
layout. The `.hires` and `.prg` extensions remain decoder-only.

For an example using a bundled Doodle image:

```sh
go run ./cmd/picsetgo -format artstudio -o /tmp/example.art testimgs/doodle/c64-vicii-hires-bitmap-rgb.dd
go run ./cmd/picsetgo -o /tmp/artstudio.png /tmp/example.art
```

Doodle and Art Studio use different default display palettes, so their RGB
previews can differ even when the native C64 color codes are identical.

### Amiga ILBM export

Import `formats/iff` or `formats/all` to enable format `"ilbm"` and the
`.iff`, `.ilbm` and `.lbm` output extensions. Saving a decoded indexed ILBM
preserves its display mode (CAMG), bitplane count, palette registers and page
geometry. AGA images keep their native depth and RGB precision. Extra Half-Brite
images keep their six bitplanes, including the bit that selects half brightness.
This works with the CLI and the `*picsetgo.Image` returned by the Go decoder.
For new indexed images, the default export profile is OCS/PAL Lowres.

`FormatOptions` accepts `*picsetgo.ILBMEncodeOptions`. For the basic Lowres path:

- `Hardware`: `"ocs"` (default), `"ecs"` or `"aga"`. OCS/ECS accept up to
  32 colors with RGB components that are multiples of 17. AGA accepts up to
  256 colors with exact 8-bit RGB components.
- `VideoStandard`: `"pal"` (default, up to 320×256) or `"ntsc"` (up to
  320×200). CAMG, pixel aspect and page dimensions describe the selected timing.
- `Compression`: `"none"` (default) or `"byterun1"`, applied per bitplane row.

There is no resizing or color reduction. Partial alpha and colors outside the
selected hardware's constraints are rejected before writing. Compatible
paletted input retains visible color indices; unused trailing palette entries
may be removed. When resaving indexed IFF images with CRNG, CCRT or DRNG color
cycles, the default export retains the cycle chunks, palette order and source
display geometry.

Setting `ModeID`, `Interlaced`, an indexed plane count or an ordered `Palette` selects the
extended indexed path: OCS/ECS/AGA, Hires, SuperHires, EHB, interlace and
overscan. `formats/amigaplanar` supplies exact preparation, analysis and explicit
color conversion; `formats/amigaraw` supplies raw planar import/export.
See the [native API details](docs/exports.md) for the indexed export profiles.

A decoded 24-bit ILBM saves as 24-bit RGB automatically. To convert another
image to 24-bit ILBM, pass `&picsetgo.ILBMEncodeOptions{Planes: 24}` or use
`-ilbm-24bit` on the CLI. Each color channel has eight bits.
A mask plane preserves binary transparency. Set `Compression: "byterun1"`
in Go to compress the output. This command converts a PNG to 24-bit ILBM.

```sh
go run ./cmd/picsetgo -ilbm-24bit -o artwork.iff artwork.png
```

The following commands save an indexed ILBM in its source mode and read it
back as PNG.

```sh
go run ./cmd/picsetgo -format ilbm -o /tmp/example.iff testimgs/iff/ilbm_1plane_checker.iff
go run ./cmd/picsetgo -o /tmp/ilbm.png /tmp/example.iff
```

### Further native context APIs

The handoff also provides explicit Go APIs for C64 graphics memory and bitmap
conversion (`formats/c64raw`, `formats/c64bitmap`), Atari 8-bit ANTIC/GTIA
(`formats/atari8`), ZX Spectrum SCR (`formats/zxspectrum`) and precision-preserving
NetPBM/PFM samples (`formats/netpbm`). Depending on the format, these APIs
expose native components, profiles, analysis and conversion without adding automatic RAW detection or
new generic CLI exporters. Existing registered decoders keep their behavior.

See [native export and context APIs](docs/exports.md) for options, ownership and
limitations, and [native API tests](docs/testing.md#native-handoff-apis) for
commands and real reference files.

### Native Atari ST/STE DEGAS export

The handoff's `formats/atarist` package provides `EncodeContext` for native
indexed rasters. It writes uncompressed or PackBits-compressed DEGAS:

| `Raster.ModeID` | Dimensions | Colors | Uncompressed | Compressed |
| --- | --- | --- | --- | --- |
| `st-low` | 320×200 | 16 | `.pi1` | `.pc1` |
| `st-medium` | 640×200 | 4 | `.pi2` | `.pc2` |
| `st-high` | 640×400 | 2 | `.pi3` | `.pc3` |

Select `"atari-st.degas"` (or an empty format string) for PI files and
`"atari-st.degas-compressed"` for PC files. Compression preserves the native
indices and palette words and uses the handoff's 40-byte PackBits blocks.

Supply `Raster.Indices` in row-major pixel order, with exactly width × height
bytes. An index outside the mode's color range is rejected before writing.
`Profile.Hardware` selects `st` (default) or `ste`. As in the handoff, the first
16 palette entries are rounded to the hardware's 3-bit or 4-bit component grid;
missing entries become black, later entries and alpha are not stored. This is
a native raster API, with no RGB-to-index conversion or resizing. PI3 uses
monochrome indices; the low bit of palette word zero controls polarity.

For example, inside a function returning `error`, with imports `bytes`,
`context`, `image/color`, `os` and
`github.com/rabenauge/picsetgo/formats/atarist`:

```go
raster := atarist.Raster{
    ModeID: "st-low", Width: 320, Height: 200,
    Indices: make([]byte, 320*200),
    Palette: []color.NRGBA{{A: 255}, {R: 255, G: 255, B: 255, A: 255}},
}
raster.Indices[0] = 1
var output bytes.Buffer
warnings, err := atarist.EncodeContext(context.Background(), &output, raster,
    "atari-st.degas", atarist.EncodeOptions{})
if err != nil {
    return err
}
// Inspect warnings before saving if preserved source sections were supplied.
_ = warnings
return os.WriteFile("example.pi1", output.Bytes(), 0644)
```

For compressed output, change the format above to `"atari-st.degas-compressed"`
and save as `example.pc1`.

An optional `ColorAnimation` is an opaque 32-byte DEGAS Elite footer. Unknown
`degas.trailing` sections are omitted with a warning by default. Compressed
output retains them after the footer when `EncodeOptions.PreserveUnknown` is
true. Uncompressed output always omits them, matching the handoff's behavior.
Output including preserved data is limited to 64 MiB and validated before
writing; cancellation and writer errors are propagated.
`VideoStandard` defaults to PAL and accepts NTSC for Low/Medium; the file does
not store timing. Interlaced profiles are rejected.

The same native API also supports `"atari-st.neochrome"` (`.neo`, ST Low only)
and `"atari-st.raw-planar"` (all three modes). NEOchrome writes a 128-byte
header and 32000-byte screen; `ColorAnimation` may contain up to eight bytes,
with shorter values zero-padded. Longer values are rejected rather than
truncated. RAW writes the 32000-byte interleaved screen without a palette or
header. NEOchrome and RAW do not append DEGAS footers or arbitrary sections.

### Atari ST/STE inspection, decoding and conversion

`formats/atarist` also provides the handoff's separate APIs:

| API | Purpose |
| --- | --- |
| `Inspect` / `InspectContext` | Validate input and report format, dimensions, planes and storage allowance |
| `DecodeContext` | Return owned pixel, index, palette and native component buffers, metadata and warnings |
| `AnalyzeContext` | Check dimensions, visible color count and hardware color constraints |
| `ConvertContext` | Explicitly convert an image into an owned native raster and preview |

Use `Options.FormatID` to select a format, or leave it empty for detection of
DEGAS/NEOchrome. `Options.Filename` can disambiguate NEOchrome and report DEGAS
extension mismatches. RAW always needs `FormatID: "atari-st.raw-planar"` and
`ModeID`; Low/Medium also need `Options.Palette`. RAW input may include trailing
bytes, retained in `Components["screen"]`; its rendered screen uses the first
32000 bytes. RAW export writes only the screen.

Decoding interprets STE palette bits and reports the hardware actually used,
so passing the returned profile to the encoder preserves that interpretation.
Without explicit timing, PAL is assumed. PI3/PC3 honor monochrome palette-word
polarity; RAW High uses white/black. The returned component buffers, palette,
pixels and profile pointer are independent of the borrowed input.

`ConvertContext` takes a `Target` and `ConvertOptions`. `Resize` accepts
`none` (default), `nearest`, `crop` or `pad`; mismatched dimensions require an
explicit choice. `Dither` accepts `none` (default), `bayer2`, `bayer4` or
`floyd-steinberg`. Conversion reduces colors to the selected hardware palette
and reports its steps. As in the fork, conversion uses RGB even at transparent
pixels and returns opaque output; analysis ignores fully transparent pixels.

For a source `image.Image` named `source`:

```go
converted, err := atarist.ConvertContext(context.Background(), source,
    atarist.Target{FormatID: "atari-st.neochrome", ModeID: "st-low"},
    atarist.ConvertOptions{Resize: "nearest", Dither: "floyd-steinberg"})
if err != nil {
    return err
}
_, err = atarist.EncodeContext(context.Background(), writer, converted.Raster,
    "atari-st.neochrome", atarist.EncodeOptions{})
return err
```

These APIs are not registered with `picsetgo.Encode`, `picsetgo.Decode` or the
CLI. The existing `degas` and `neochrome` decoders retain their ST palette
behavior; use `atarist.DecodeContext` for STE previews. Unpacked reference
images, conversion PNGs and native buffers are in `testimgs/atarist`.

```sh
go test ./formats/atarist ./internal/rasterconvert
```

### Adding an export format

Implement `picsetgo.Encoder` in a codec package:

```go
type Encoder interface {
    FormatInfo() picsetgo.ExportFormatInfo
    Encode(w io.Writer, img *picsetgo.Image, options any) error
}
```

Register an instance with `picsetgo.RegisterEncoder`, normally from `init()`:

```go
func init() {
    if err := picsetgo.RegisterEncoder(MyEncoder{}); err != nil {
        panic(err)
    }
}
```

Here `MyEncoder{}` denotes your concrete implementation. Its metadata must
include a format name, at least one extension and at least one concrete MIME
type without parameters. Names/extensions contain ASCII letters, digits,
`-`, `_` or `+`; extensions may have a leading dot. The first extension is the
default output suffix, and the first MIME type is used for data URLs. Names and
extensions are normalized to lowercase. Duplicate names or extensions are
rejected atomically, leaving the registry unchanged. Registration copies the
metadata and cannot replace an existing encoder.

Encoders must support concurrent calls, keep the writer open, and leave source
images and options unchanged. Validate option types and values before writing;
wrap `ErrInvalidEncodeOptions` for unsupported settings. A still export receives
an image with `Frames` omitted. Animation encoders receive the original frame
semantics, including GIF partial frames and metadata described below. They must
interpret these correctly; this API does not normalize animation playback.

Importing the codec package registers it for all shared helpers. Add its import
to the CLI build (or the application's codec bundle) to expose it automatically
in CLI help, extension selection and `-export-formats-json`. No CLI dispatch
changes are needed. Decoder registration remains separate: supporting import
of a format does not imply support for export. See
[`encode_example_test.go`](encode_example_test.go) for a compilable example.

### GIF animation playback

Decoded GIF `Frames` contain the original partial images with their offsets,
local palettes, transparent pixels and delays. They are not composited canvas
snapshots. `Meta` includes `disposal` (`[]int`, one method per frame),
`loopCount` (`int`, -1 for one play, 0 for unlimited, otherwise additional
plays), `backgroundIndex` (`int`) and `globalPalette` (`color.Palette`, possibly
empty). These fields supplement `width`, `height` and `frames`.

Picsetgo checks the logical screen area and the sum of the stored frame areas
before decoding GIF pixels. Each is limited to 100 million pixels, and a GIF
can contain up to 4,096 frames.

`EncodeGIF` preserves this playback information for decoded GIFs, including
Background/Previous disposal, the global background and finite or absent loop
extensions. Nonpositive frame delays retain the existing 10-centisecond
export default. PNG export uses the first raw frame. For the excess-image-data
compatibility fallback, only that first frame is recovered and a warning is
returned; subsequent animation frames are not recovered.

### Amiga ANIM export

Use an `.anim` output path to save a sequence as Amiga IFF ANIM. For example,
this converts an animated GIF, including offset overlays and their disposal.

```bash
go run ./cmd/picsetgo -o animation.anim input.gif
```

To resave a decoded HAM6 or AGA HAM8 animation with its original pixel commands,
base palettes and deltas, keep the frames and their pixels in source order:

```bash
go run ./cmd/picsetgo -animation all -o copy.anim testimgs/iff/Tie.iff
```

Frame durations, pixel aspect, brush hotspot and comments can be edited
before native export. Pixel edits use the indexed encoder and must fit its palette.

The Go equivalent is `picsetgo.Encode(w, img, "anim", nil)` with
`formats/iff` or `formats/all` imported. For indexed output the encoder writes ILBM
frames and stores subsequent changes as ANIM-5 byte-vertical deltas where
representable. It supports up to 256 opaque colors per frame and binary
transparency. Frame delays use 1/60-second ticks. Select `-animation first`
to write a single-frame ANIM.

Frames that require all 256 opaque colors plus transparency use a separate
mask plane in a full bitmap. When the colors in these masked frames change,
picsetgo reads each palette. FFmpeg 7.1.5 can continue displaying the first
palette. Some players also require delta frames for updates to ordinary
indexed images.

### IFF ANIM to animated GIF

To convert an ANIM-5, ANIM-7 or ANIM-8 file (`.anim` or `.iff`) to GIF, run

```bash
go run ./cmd/picsetgo -o animation.gif input.anim
go run ./cmd/picsetgo -format gif -o animation.gif input.iff
```

Selecting a `.gif` output path enables GIF export automatically. The library
equivalent is `picsetgo.DecodeFile` followed by `picsetgo.EncodeGIF`.
All decoded ANIM frames are exported with their frame delays and palette
changes, and the GIF loops continuously. The decoder rounds elapsed time from
1/60-second ticks to centiseconds at each frame boundary. For example, 60 frames
of two ticks each take exactly two seconds in the exported GIF. Transparent pixels remain transparent
and moving pixels do not leave trails between frames. Up to 256 colors per
frame, including a transparent entry, are preserved exactly; richer images
such as HAM frames are quantized to fit a GIF palette.

ANIM-5 supports replacement and XOR byte-vertical deltas. ANIM-7 and ANIM-8
support both 16-bit and 32-bit vertical deltas. An animation can start with
a full ILBM bitmap or an ANIM-7/8 delta against cleared bitplanes. Later frames
can switch delta methods or supply a new full bitmap. Animation input supports
up to eight color bitplanes. PNG exports the first frame.

## Identification and bounded previews

Import `github.com/rabenauge/picsetgo/formats/all` for its registration side
effects, or link just the formats your application accepts.

- `MatchSignature(header)` returns a format name and a boolean from at most
  128 bytes. It ignores length-only matches and does not validate the file.
  A negative result leaves room for formats that need a directory or a complete
  header. A short TIFF prefix can also belong to a RAW container.
- `Identify(data)` uses the full decoder precedence and returns `ImageInfo`
  with `Format`, `MimeType`, `Width` and `Height`. It reads headers without
  reconstructing pixels. A decoder can report zero dimensions when a header
  cannot establish them, for example on a classic Amiga DiskObject. MIME types
  come from the registry and can be empty. Check the error even on a match.
- `DecodeWithLimits(data, DecodeLimits{...})` requests a full image.
  Width, height and pixel limits apply to its original raster.
- `DecodePreview` reads a bounded stream. `DecodePreviewBytes` accepts bytes
  already read from a file, an archive or a network service. Both return
  one still image and preserve decoder warnings. The caller owns the source.

```go
options := picsetgo.PreviewOptions{
    MaxWidth:        1024,
    MaxHeight:       1024,
    MaxInputBytes:   64 << 20,
    MaxPixels:       100_000_000,
    MaxDecodedBytes: 320 << 20,
    AutoOrient:      true,
}
preview, err := picsetgo.DecodePreview(ctx, reader, options)
if err != nil {
    return err
}
return picsetgo.Encode(output, preview, "png", nil)
```

The output fits the requested box without enlargement. The default box is
1024 × 1024. Set `FullSize` to skip resizing and native reduction. Decode
limits still apply.

- Camera RAW selects a stored preview before decoding. With `FullSize`, it
  requests the largest available preview.
- PSD and PSB can return an embedded thumbnail if the saved composite exceeds
  the budget, even with `FullSize`. Check `Image.Warnings` for this fallback.
- GIF previews use the first frame on its logical screen. A complete
  frame followed by excess image data can produce a warning.
- ANI previews use the first playback step. IFF ANIM previews use the
  initial bitmap. IFF still previews skip color-cycle snapshots.
- Krita and OpenRaster use a saved PNG projection. If the projection is
  missing, OpenRaster budgets the layers and the reconstructed canvas together.
- EPS imports embedded TIFF or EPSI data without executing PostScript.

A zero input, pixel or byte limit retains the library ceilings of 512 MiB
encoded, 100 million full-raster pixels and 512 MiB decoded. Negative budgets
are invalid. `MaxInputBytes` also limits the expanded PNG archive member.
`MaxDecodedBytes` starts with a conservative four or eight bytes per
display pixel. Native float channels, padded JPEG and WebP planes, retained
icon states, document layers and distinct animation buffers may need more.
Repeated ANI steps and repeated OpenRaster layer sources share storage.
A still preview can fit even when the complete animation would exceed the
budget. The decoder also forwards the limit to codecs with their own
work-buffer checks. libheif 1.20 and later can enforce
the budget on the native context as well. Source and result limits apply
independently. The limit does not cover total process memory, metadata,
every codec-private allocation or simultaneous requests. Header-aware codecs
check dimensions before full decoding. All returned rasters are checked.
Use `errors.Is` with `ErrInputTooLarge` or `ErrDecodeLimit` for caller limits.
The reader checks cancellation between reads. Native decoding checks it
between batches. A blocking read or a non-interruptible codec call must return
before cancellation can take effect.

### JPEG display orientation

Set `PreviewOptions.AutoOrient` to apply all eight EXIF orientations,
including mirrored images, in `DecodePreview` and `DecodePreviewBytes`.
The JPEG decoder reads the primary TIFF directory in the first EXIF APP1
segment before the scans. It accepts both byte orders and ignores thumbnail
orientation. Missing or unusable orientation data leaves the pixels in
stored order.

The requested box describes the displayed image. For orientations 5–8
the decoder exchanges the axes of that box before reduction, then turns
the fitted pixels. A 120 × 90 JPEG tagged with orientation 6 fits a 6 × 8
box at 6 × 8. With `FullSize: true` it displays at 90 × 120. Use
`preview.Bounds()` for the displayed dimensions. Header dimensions and
source metadata still describe the stored image.

Orientation is off by default. `Identify`, `Decode`, `DecodeWithLimits` and
the original JPEG bytes are unchanged. This option applies to standalone
JPEG previews, including native reduction. Embedded RAW images retain the
[camera preview orientation rules](#camera-raw-preview-import).

### Optional native JPEG and PNG reduction

Import `github.com/rabenauge/picsetgo/adapters/nativepreview` and set
`options.Reduce = nativepreview.Reduce` when `nativepreview.Available` is true.
Only this adapter needs CGo, pkg-config, libjpeg and libpng 1.6. The regular
registry, CLI and browser do not link those libraries. Without the adapter
a full raster must fit before Go can resize it.

The adapter accepts at most 64 MiB of input and one billion source pixels.
The longest output edge is at most 1024 pixels. libjpeg uses scaled scanlines.
Multi-scan sequential and progressive inputs share one coefficient slot per
process, a 64-scan ceiling and a 320 MiB coefficient ceiling. The caller's
decoded byte budget also includes the output raster. libpng averages pixels
with alpha into bounded accumulators and retains one source row, including
for Adam7. It caps each source edge at one million pixels. The same reducer
can handle PNG projections from Krita and OpenRaster.

### External palettes

An indexed GVR, Dreamcast PVR or TEX0 may need a second file.
Discover it using the caller's filesystem and authorization rules.
Verify the input limits on the first
attempt before retrying. The decoder validates the companion resource,
including a palette followed by a string table.

```go
img, err := picsetgo.DecodePreviewBytes(ctx, data, options)
var missing *picsetgo.CompanionRequiredError
if errors.As(err, &missing) && missing.Kind == "palette" {
    palette, readErr := readCompanion(ctx, missing.Extension)
    if readErr != nil {
        return nil, readErr
    }
    options.Palette = palette
    return picsetgo.DecodePreviewBytes(ctx, data, options)
}
return img, err
```

The extensions include the leading dot (`.gvp`, `.pvp` or `.plt0`).
Only indexed Dreamcast PVR layouts request a PVP file containing a PVPL
palette. Direct-color Dreamcast and PowerVR textures decode on their own.
An empty or damaged PVP is invalid and does not trigger a second request.
`RegisteredPaletteExtensions()` lists possible companion suffixes for cache
invalidation. For a full texture, use `DecodeWithPalette(data, palette)` directly. The TEX0 error still matches
`tex0.ErrPaletteRequired` through `errors.Is`.

## Format registry API

Use `-format-capabilities` to see which operations your build supports
without opening an image. A format key returns one JSON object. `all`
returns an array sorted by key.

```bash
picsetgo -format-capabilities png
picsetgo -format-capabilities all
```

In Go, import the codecs you need and supply a metadata registry.
This example uses all bundled codecs and adapters.

```go
import (
    "fmt"

    "github.com/rabenauge/picsetgo/capabilities"
    _ "github.com/rabenauge/picsetgo/formats/all"
    "github.com/rabenauge/picsetgo/metadata/all"
)

func showFormats() error {
    registry, err := all.NewRegistry()
    if err != nil {
        return err
    }
    for _, c := range capabilities.Registered(registry) {
        fmt.Println(c.Format, c.CanDecode, c.CanEncode)
    }
    if c, ok := capabilities.Lookup("png", registry); ok {
        if c.Encoder != nil {
            fmt.Println("Maximum bits per channel", c.Encoder.MaxBitDepth)
        }
        if c.Metadata != nil {
            fmt.Println("ICC editing", c.Metadata.CanWriteICC)
        }
    }
    return nil
}
```

Both functions return independent snapshots. Pass `nil` for codecs alone.
Lookup trims whitespace and ignores case. Each key appears once, including
keys with only a decoder, an encoder or a metadata adapter. The optional
`decoder` and `encoder` objects keep their own extensions and MIME types.
Check `canDecode` before offering pixel decoding. HEIC can be recognized
even when the build omits libheif. A `paletteExtension` such as `.plt0`
identifies a possible companion file.

The optional `metadata` object includes field operations and constraints.
Use `metadata.format` for adapter calls. ILBM, PBM, ACBM and ANIM share
`iff`, and XYZE uses `radiance`. An adapter registered directly for the
codec key takes precedence. Individual files can impose further limits.

### Decoder capabilities

Read `c.DecoderCapabilities` in Go or `decoderCapabilities` in JSON.
The object is present when a decoder is registered. Check `canDecode`
for backend availability first. A true flag applies to at least one
supported variant. Inspect the file to determine which features it uses.

| JSON field | Meaning |
| --- | --- |
| `supportsAnimation` | Decoding can populate `Image.Frames`, including palette cycles and ZX Spectrum FLASH. PNG, WebP and JPEG XL import a still. |
| `supportsTransparency` | Some pixels can be transparent, including binary masks. |
| `supportsHDR` | Native HDR samples are available through the format package, including PFM through `netpbm.DecodeSamplesContext`. |
| `maxBitDepth` | Maximum retained bits per color channel. For RGBE and XYZE this counts the eight component bits. |
| `supportsMipmaps` | The package lets callers select a stored mip level. |
| `supportsMultipleImages` | Callers can access distinct images such as TPL textures, OpenRaster layers or Amiga icon states. Frames, mipmaps, previews and automatic selection of one rendition are excluded. |
| `supportsEmbeddedPreview` | The package can read a stored preview or thumbnail, as in Camera RAW, EPS or Photoshop files. |
| `supportsExternalPalette` | The decoder accepts a companion through `DecodeWithPalette`. |
| `supportsStreaming` | `DecodeReader` can dispatch to the decoder's own forward reader. Buffering depends on the codec and input. Seekable reader support alone does not qualify. |

Custom decoders can implement `picsetgo.DecoderFeatureProvider` by returning
`picsetgo.DecoderFeatures` from `DecoderFeatures()`. Use `new(true)` or
`new(false)` for known flags. A nil flag or a zero bit depth means unknown
and is omitted from JSON. The registry derives the last two flags from the
decoder's methods. See the [WASM API](docs/wasm.md#format-capabilities)
for direct JavaScript and worker queries.

### Decoder discovery

Use `picsetgo.RegisteredFormatInfos()` to get the currently registered decoders
as machine-readable data:

```go
infos := picsetgo.RegisteredFormatInfos()
```

The CLI exposes the same data as JSON:

```bash
go run ./cmd/picsetgo -formats-json
```

`Decode` and `Identify` check registered decoders in three stages.

1. `picsetgo.SignatureMatcher` checks file signatures, such as TIFF and NetPBM.
2. `picsetgo.StructureMatcher` checks the file layout for formats without
   a unique signature, such as BTI, WBMP and XWD.
3. `Decoder.Match` applies the remaining heuristics, including file length.

The first match in registration order wins within each stage. A more specific
decoder can take precedence over a matching container signature when both
decoders opt in. For example, TIFF allows the [Camera RAW decoder](#camera-raw-preview-import)
to recognize a RAW file with a TIFF header even if TIFF registered first.
If the selected decoder fails, PicSetGo returns its error without trying
another format.

## Wails-style usage

Bind `adapters/wails3.GfxService` in your Wails3 app. The service method returns
a Data URL that can be assigned to an image source in the frontend.

```go
src, err := wails3.GfxService{}.LoadImage("input.iff")
```

Frontend:

```ts
img.src = await GfxService.LoadImage(path)
```

## Adding another format

Create a package that implements `picsetgo.Decoder` and registers itself:

```go
package myformat

import "github.com/rabenauge/picsetgo"

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }
func (Decoder) Format() string { return "myformat" }
func (Decoder) Match(data []byte) bool { return len(data) > 4 /* ... */ }
func (Decoder) Decode(data []byte) (*picsetgo.Image, error) { /* ... */ }
```

Then import it for side effects:

```go
import _ "your/module/formats/myformat"
```

## Current IFF bitmap limitations

The IFF bitmap decoders read indexed and 24-bit planar ILBM, ACBM contiguous
bitplanes, HAM6/HAM8, Extra Half-Brite (EHB), 8-bit chunky PBM and Atari ST
VDAT-compressed bitplanes. ANIM-5, ANIM-7 and ANIM-8 can be exported to GIF or ANIM.

For IFF bitmaps, `-info-json` and the Go API expose the BMHD pixel aspect as
`xAspect` and `yAspect` and list ANNO comments in file order under `annotations`.
ILBM and ANIM export preserve the source aspect and comments. ANIM stores the
comments in its first ILBM frame. An explicit indexed display profile supplies
its own pixel aspect. Optional GRAB brush hotspots use signed pixel coordinates
`grabX` and `grabY` and survive ILBM and ANIM export.

Saving an ACBM as ILBM or extracting an ANIM still with `-animation first`
preserves the source mode, bitplanes and palette, including AGA images.

PCHG can change palette registers on individual scanlines in indexed, EHB and
HAM images. The decoder reads RGB444 and 32-bit records, including Huffman
compression. Sliced HAM (SHAM) and Dynamic HiRes/HAM (CTBL) images can
also supply a different palette on each scanline. In interlaced SHAM images
each palette covers two lines. The default ILBM export retains the original
scanline palette chunks and bitplanes.

Palette animation supports CRNG, Graphicraft CCRT and Deluxe Paint IV DRNG.
DRNG cycles can combine nonadjacent palette registers with explicit RGB colors.
EHB derives half-bright colors from the current base registers on every frame.
HAM6 and HAM8 replay the hold-and-modify commands on each scanline as the
registers change. Mask planes and transparent pixels retain their opacity.

The default ILBM export preserves cycle chunks and the registers they use,
including colors absent from the first frame. HAM6 and HAM8 stills retain
their original pixel commands and base palette. Rendered cycle previews have
a minimum delay of 20 ms and a limit of 120 frames.

## Current Atari 8-bit Graphics 0 limitations

The Atari 8-bit decoder renders 40x24 character screen dumps with the standard
128-character 8x8 font, including inverse-video screen codes. Because raw
GR0/ASC/SCR files contain no palette or font metadata, output uses the
monochrome reference colors black and `#EEEEEE`. Custom companion fonts and
color files are not loaded yet.

## Current DEGAS limitations

The DEGAS decoder supports standard Atari ST low, medium, and high resolution
screen images in uncompressed DEGAS and PackBits-compressed DEGAS Elite files.
TT extended PI4/PI5/PI6 variants and color animation playback are not decoded
yet.

## Current NEOchrome limitations

The NEOchrome decoder supports standard Atari ST `.neo` still images in low,
medium, and high resolution. The 640x400 virtual-canvas variant and color
animation playback are not decoded yet.

## Amiga Workbench icons

Picsetgo reads and writes native AmigaOS 4 ARGB icons in Pure Go. It also
imports PNG-based Workbench icons identified by a valid `icOn` chunk or two
consecutive PNG streams.

```sh
picsetgo -o preview.png icon.info
picsetgo -o new-icon.info drawing.png
```

Export creates an ARGB Workbench project icon with a classic planar fallback.
Dimensions are 1–256 pixels per axis and channels are stored at 8 bits,
including partial alpha. An imported ARGB or PNG icon's selected state is
carried over when exporting to `.info`. Both states must have the same
dimensions. For PNG output, Picsetgo writes the primary image.

The Go API exposes the optional selected state through
`amigaicon.IconMetadata.Selected` on the decoded image's `Hardware` field.
Pass `*amigaicon.OS4EncodeOptions` as `EncodeOptions.FormatOptions` to supply
a selected image explicitly. Picsetgo generates the Workbench project
properties for each export.

The Amiga icon decoder supports classic DiskObject/Intuition Image, NewIcon
ToolTypes and OS 3.5 GlowIcon (`FORM ICON` / `FACE` / `IMAG`) color images.
It prefers ARGB, then GlowIcon, NewIcon and classic imagery. If a preferred
representation is damaged, it falls back with a warning when another remains usable.
Extensions are located through serialized DiskObject sections, including
DrawerData, image states, DefaultTool, ToolTypes, ToolWindow and DrawerData2;
marker-like bytes inside raster or string contents are not treated as icons.

NewIcons support per-string 7-bit encoding, zero runs, private RGB palettes,
index-zero transparency, dimensions up to 93x93 and up to 512 stored palette
entries for extended-palette compatibility. Residual line bits are discarded
as in the AROS reader. GlowIcons support 1..8-bit compressed samples,
uncompressed byte indices, raw/compressed RGB palettes, per-image transparent
indices and palette inheritance between normal and selected images. Both
return their own color-image dimensions and preserve transparency in PNG.

Normal and selected states are Workbench alternatives and leave `Frames` empty.
The normal image is returned when usable. A selected image can be used as fallback.
Metadata includes `variant` (`classic`, `newicon`, `glowicon`, `argb`, `pngicon`),
color-image `imageCount`, `selectedImage`, `depth` and `colors` as applicable.
The DiskObject `type` metadata now reads the correct header field.

Classic Workbench colors depend on the screen palette. Picsetgo displays classic
images with a fixed Workbench-like palette.

## BMP support and limitations

Supported (covered by pixel-level tests):

- `BITMAPINFOHEADER` (40 bytes), the 52/56-byte mask extensions, and
  `BITMAPV4HEADER` / `BITMAPV5HEADER` (108/124 bytes).
- `BITMAPCOREHEADER` (12 bytes) with 1-, 4-, 8-, or 24-bit pixels and
  three-byte palette entries, including BMP files smaller than 54 bytes.
- Uncompressed 1-, 4-, and 8-bit indexed color, 16-bit RGB555, 24-bit BGR,
  and 32-bit BGRX. The unused byte of a normal 32-bit `BI_RGB` BMP is ignored;
  its pixels are opaque.
- `BI_BITFIELDS` at 16/32 bits, including RGB555, RGB565, and generic
  contiguous, non-overlapping RGB masks. Channel values are scaled to 0–255.
- `BI_ALPHABITFIELDS` at 16/32 bits with a required alpha mask. RGB masks
  follow a 40-byte header or occupy the extended header's mask fields;
  alpha follows a 40-byte `BI_ALPHABITFIELDS` header or resides in a
  56/108/124-byte header. An explicit alpha mask in those larger headers is
  also honored for `BI_BITFIELDS`. Absent alpha means opaque pixels.
- Bottom-up and top-down uncompressed/bitfield BMPs, with DWORD row padding.
- Bottom-up RLE4/RLE8: encoded and absolute runs, EOL, EOB, delta, and word
  padding. Skipped pixels use palette index 0. A nonzero `biSizeImage` bounds
  the compressed stream; if zero, the BMP stream must still end with EOB.
- Explicit pixel offsets, including gaps before pixel data. Malformed masks,
  palette indices, offsets, dimensions, truncated data and out-of-bounds RLE
  commands are rejected with errors.

Not supported:

- DIB payloads compressed as JPEG or PNG; OS/2 2.x headers and compression
  extensions; header sizes other than 12, 40, 52, 56, 108, and 124 bytes.
- Color management using V4/V5 color-space, gamma or ICC profile metadata;
  color channels are decoded without applying these transforms.
- Top-down RLE images (invalid for these DIB compression modes).

## Windows ICO support and limitations

Run `picsetgo -o app.ico source.png` to create a Windows icon. In Go, import
`formats/ico` and call `ico.Encode(w, img)`, or select `"ico"` in the shared
export API. Each file contains 16, 24, 32, 48, 64, 128 and 256 pixel square
renditions. The encoder centers the source image, preserves its aspect ratio
and fills any margins with transparency. It stores each size as a 32-bit RGBA
PNG for Windows Vista and later.

The decoder supports:

- `.ico` files containing PNG images or DIB images with any of the header
  sizes listed above, including 12-byte CORE headers.
- Uncompressed 1/4/8-bit indexed, 16-bit RGB555, 24-bit, and 32-bit DIBs;
  CORE headers support 1/4/8/24 bits.
- 16/32-bit `BI_BITFIELDS` and `BI_ALPHABITFIELDS`, including RGB565,
  generic masks and explicit alpha, using the shared DIB implementation.
- Bottom-up RLE4/RLE8 DIBs with a nonzero `biSizeImage` specifying the
  compressed XOR data length. The AND mask follows that entire data region.
- AND-mask transparency. For 32-bit `BI_RGB`, alpha bytes are used if any
  are nonzero; otherwise pixels start opaque and the AND mask determines
  transparency. Explicit bitfield alpha is preserved even when all values
  are zero. An AND-mask bit can make a pixel fully transparent in either case.
- 32-bit DIBs may omit the entire AND mask. Partial masks are rejected;
  other bit depths require a complete mask.
- Positive doubled DIB heights for XOR plus AND data. Directory dimensions
  must match the actual image; zero directory dimension bytes mean 256 pixels.
- Multiple entries: return the largest decodable image, prefer higher declared
  color depth on size ties, and preserve directory order for equal candidates.
  Invalid entry offsets/sizes and undecodable payloads are skipped so a later
  valid image can be selected. `imageCount` retains the directory entry count.

Not supported:

- Top-down ICO DIBs; the BMP negative-height interpretation is not applied
  to ICO's doubled-height layout.
- RLE ICO DIBs without a declared compressed image size; shared DIB limitations
  listed above also apply. PNG ICO entries are supported independently of
  unsupported PNG compression inside a DIB.
- Access to all icon renditions through the public API and destination-dependent
  legacy XOR screen-inversion effects.

The tests in `formats/bmp`, `formats/ico`, and `internal/dib` cover concrete
pixel values, orientation, transparency, selection/fallback, truncation,
invalid input and arithmetic limits. BMP and ICO also provide fuzz targets.

## Windows cursor import

Picsetgo imports static Windows cursors (`.cur`) and RIFF ACON animations
(`.ani`). CUR shares the ICO decoder for embedded PNG and DIB images, including
alpha and AND-mask transparency. It selects the largest readable rendition and
reports its top-left-relative hotspot as `hotspotX` and `hotspotY`. The masks
in some monochrome cursors tell Windows to invert whatever is behind the
pointer. A standalone image cannot reproduce those screen-dependent pixels.

ANI reads embedded CUR and ICO frames in playback order, including repeated
frames. The optional rate table and the animation's default rate use 1/60-second
ticks. GIF export converts their timing to centiseconds. PNG export uses the
first playback step. Smaller frames are padded with transparency at the right
and bottom so their original hotspot coordinates stay valid. Use `-info-json`
for the step sequence, timing in ticks and the individual source cursor hotspots. ANI files containing raw frame
data without embedded cursor or icon directories are unsupported.

```sh
picsetgo -info-json pointer.cur
picsetgo -o pointer.png pointer.cur
picsetgo -o animated.gif pointer.ani
```

Import `formats/cur`, `formats/ani` or `formats/all` to enable Picsetgo
detection. Use `cur.Decode(r)` or `cur.DecodeConfig(r)` for a known CUR
stream. CUR shares its four-byte prefix with common TGA files, so Picsetgo
also inspects the cursor directory during detection. The optional
`formats/stdimage` bridge registers ANI's RIFF signature.

## Softimage PIC import

Picsetgo detects Softimage PIC by its binary signature, so a Radiance HDR file
with the same `.pic` extension still uses the Radiance decoder. The Softimage
decoder supports unsigned 8- and 16-bit channel samples, including split RGB
and alpha packets with different sample depths. It reads raw, pure RLE and
mixed RLE scanlines and preserves 16-bit precision when exporting PNG.

```sh
picsetgo -o picture.png render.pic
```

Import `formats/softimagepic` or `formats/all` for this decoder. To build a
CLI containing just these three importers, use
`make build FORMATS=softimagepic,cur,ani`.

## Current C64 HiRes / Art Studio limitations

The C64 HiRes decoder renders standard 320x200 bitmap files with 8000 bytes of
bitmap data, 1000 bytes of per-cell screen colors, and an optional border color
byte. It accepts raw Art Studio-compatible frame data and PRG-style files with a
two-byte load address. It also accepts 9009-byte native containers with load
address `$2000` and a seven-byte trailer, which is retained separately from
border-color metadata. Compressed or executable viewer-wrapper files are not
decoded yet.

## Current Koala limitations

The Koala decoder renders standard 320x200 C64 multicolor bitmap output with double-wide pixels. 
It accepts the common 10003-byte files with a two-byte load address and raw 10001-byte payloads without one.

## Current PCX limitations

The PCX decoder supports RLE-compressed 1-bit monochrome, packed 2/4-bit
indexed, 2/3/4-plane EGA/CGA-style indexed, 8-bit VGA-palette indexed, and
24-bit RGB files. Non-standard uncompressed PCX variants are not decoded yet.

## Current TGA limitations

The TGA decoder supports uncompressed and RLE-compressed color-mapped, truecolor,
and grayscale images. Color-mapped images currently support 8-bit pixel indices;
Huffman/delta-compressed TGA types 32/33 and interlaced images are not decoded
yet.

## Current TIFF limitations

The TIFF decoder uses `golang.org/x/image/tiff` for classic little- and
big-endian TIFF files. Supported color models and compression methods follow
that library. The first directory is normalized when older scanners store
its tags out of order. For a single uncompressed strip with no byte-count tag,
the decoder derives the exact raster length only when the required layout fields
are present and the bytes fit in the file. Only the first image of a multi-page
TIFF is returned; BigTIFF and automatic orientation correction are not
supported. PNG export preserves decoded 16-bit channels and alpha.

For seekable TIFF files, Picsetgo uses random access to read the directories
and raster data needed for the first page. Forward-only inputs and files
requiring the legacy directory repairs use buffered decoding.

Image dimensions are checked before raster decoding. In addition to the shared
pixel limit, a conservative eight bytes per pixel must fit the 512 MiB buffer
limit, including when the source uses fewer bytes per pixel.

## PlayStation TIM import and export

```sh
picsetgo -o texture.tim source.png
picsetgo -tim-bpp 4 -o sprite.tim sprite.png
```

Export defaults to 16-bit RGB555. Use `-tim-bpp 4` or `8` for an embedded
16- or 256-color palette, or `-tim-bpp 24` for full RGB. The 4-bit mode requires
a width divisible by four, and 8-bit requires an even width. Indexed output
keeps all distinct RGB555 colors that fit and quantizes larger palettes.
In indexed and 16-bit output, alpha below 128 becomes transparent. The other
pixels are visible, including black. The 24-bit mode composites alpha over white.

In Go, import `formats/tim` or `formats/all` to register the encoder. Use
`tim.Encode(w, img, &tim.EncodeOptions{BitDepth: 8})` or pass the same options
in `picsetgo.EncodeOptions.FormatOptions`. Export creates a new TIM from the
rendered pixels at VRAM (0, 0). The image and palette must fit in 1024 words
by 512 rows. Indexed output places its palette below the image, or to its
right when the image uses all 512 rows.

The TIM decoder supports uncompressed 4-bit and 8-bit images with an embedded
CLUT, 16-bit RGB555/STP images, and 24-bit RGB images. Widths are interpreted in
16-bit VRAM words; 24-bit row padding is skipped. VRAM positions, color depth,
original flags and palette information are exposed as metadata. TIM signatures
take precedence over raw screen-dump length heuristics.

If a CLUT contains several palettes, the first is used and a warning is returned.
Indexed images without an embedded CLUT, mixed-mode textures, compressed TIM
variants, and separate PXL/CLT files are not supported.

For indexed and 16-bit images, color word `0x0000` is transparent and `0x8000`
is opaque black. Other colors with the STP bit set are rendered opaque and
reported in `semiTransparentPixels` metadata with a warning: actual PSX blending
depends on GPU state and background data absent from TIM files. 24-bit images
are opaque, including black pixels.

Nonzero reserved flag bits are ignored with a compatibility warning, as required
by the bundled TIM samples. Blocks may have two-byte alignment padding; invalid
block sizes, dimensions and truncated data are rejected. Bytes after the first
image are ignored with a warning.

## Current PlayStation 2 TIM2 limitations

The TIM2 decoder supports standard revision 4 files with 16- or 128-byte
alignment, 4/8-bit indexed images, and 16/24/32-bit direct color. Palettes may
contain 16-bit RGBA, packed 24-bit RGB or 32-bit RGBA entries. Sequential
CSM1/CSM2 palettes and CSM1 compounded palettes are decoded in the correct order.

The first picture, base mipmap level and first palette are returned. Additional
pictures, mipmap levels and palettes are reported through metadata and warnings;
they are not treated as animation. Picture framing and mipmap size tables are
validated, and user/extended headers are skipped using the declared header size.
GS register values are preserved as metadata.

RGB16 uses A1B5G5R5, with the reference reader's zero-filled expansion of RGB
channels (maximum 248) and binary alpha. RGBA32 alpha is doubled and clamped to
255, so PS2 alpha `0x80` becomes fully opaque. RGB24 images/palettes are opaque.
GPU texture blending and TEXA/FBA/PABE rendering effects are not applied.

Other revisions, CLUT2 files, and game-specific tiled/swizzled image payloads
are not supported. The automated tests use synthetic fixtures without network
access. All eleven images from the original TIM2 reference archive were also
converted during development, including its CSM2 and 128-byte alignment variants.

## SGI RGB and Sun Raster import

SGI RGB reads planar grayscale, grayscale with alpha, RGB and RGBA, with
either verbatim or RLE rows. It retains 8- or 16-bit samples and corrects
the bottom-up row order. A 16-bit SGI image exported to PNG retains its
original channel precision.

Sun Raster reads old, standard, byte-encoded RLE and RGB-order rasters.
The importer handles 1-, 4- and 8-bit grayscale or indexed pixels, planar
RGB palettes, and 24- and 32-bit direct color. In 32-bit files the unused
byte is skipped and the output is opaque.

```sh
picsetgo -o frame.png frame.rgb
picsetgo -o scan.png scan.ras
```

## GIM and PVR import

Sony GIM imports the first frame at full resolution. It reads RGB565,
RGBA5551, RGBA4444, RGBA8888, indexed color with an embedded palette, and
DXT1, DXT3 and DXT5 including their EXT variants. The importer handles
both header byte orders and PSP-tiled direct-color and indexed textures.

Dreamcast PVR imports linear, twiddled and vector-quantized textures.
The decoder reads RGB565, ARGB1555, ARGB4444 and YUV422. Indexed Dreamcast
textures use a separate PVP palette (`PVPL`). The texture layout distinguishes
Dreamcast PVR from the Sega Xbox files that also begin with `PVRT`.

Imagination PowerVR v2 and v3 import a single 2D surface at full resolution.
Both read ETC1, packed color, PVRTC1 RGB/RGBA and PVRTC2 RGBA at 2 or 4 bits per pixel, and DXT1–DXT5.
Version 2 accepts the five row-major DXT layouts (`0x20`–`0x24`) and the
SDK’s BC1–BC5 layouts (`0x80`–`0x89`), including BC1–BC3 sRGB and signed
BC4/BC5. DXT2 and DXT4 are converted to straight alpha.

Version 3 also reads ETC2, EAC, ASTC 2D LDR, BC4–BC7, 16-bit normalized channels, and 16- or 32-bit
floating-point channels. BC1–BC5 accept the SDK’s unsigned normalized integer
channel type (8), and BC4/BC5 also accept its signed counterpart (9).
BC6H uses linear color with signed (12) or unsigned (13) float samples.
Texture orientation applies to the native HDR samples as well as the preview.
In Go, `pvr.BC6HImage.Pix` holds the original half-float RGB samples and
`pvr.FloatImage.NativeRGBAFloat32At` exposes uncompressed floating-point samples.
[PowerVR container specification](https://docs.imgtec.com/specifications/pvr-file-format-specification/html/topics/pvr-header-format.html)

```sh
picsetgo -o icon.png icon.gim
picsetgo -o material.png material.pvr
picsetgo -palette colors.pvp -o sprite.png sprite.pvr
```

Use the `gim`, `pvr`, `sgi` and `sunras` package names for selective
builds. In Go, `picsetgo.DecodeWithPalette(textureBytes, paletteBytes)`
reads an indexed Dreamcast PVR and its companion palette. For a preview,
handle the [external palette request](#external-palettes) and pass the PVP
bytes in `PreviewOptions.Palette`.

## TEX0, GVR and XVR import

The importer reads the full-resolution image of a standalone texture.

- **TEX0** reads Wii BRRES texture sections in versions 1, 2 and 3. It uses
  the same GX decoder as TPL and BTI for all eleven pixel formats. Indexed
  C4, C8 and C14X2 textures use a companion PLT0 palette (version 1 or 3).
  [TEX0 layout](https://mkwiiki.org/wiki/TEX0)
- **GVR** reads Sega `GVRT` textures, including files with a leading `GCIX`
  or `GBIX` global index. It supports grayscale, intensity with alpha,
  RGB565, RGB5A3, RGBA8, CMPR and indexed C4/C8. Indexed textures can carry
  their own palette or use a separate GVP file. For a multi-bank GVP the
  importer uses the first bank. It interprets palette entries as standard
  GX IA8, RGB565 or RGB5A3. Some Sonic Adventure assets give the same format
  IDs game-specific meanings. [Sega texture formats](https://sadocs.unreliable.network/wiki/Texture_Editor)
- **XVR** reads Sega Xbox and PC textures, including `XVRT` and Xbox-specific
  `PVRT` layouts. Supported XVRT pixels include packed 16- and 32-bit color,
  8-bit alpha (A8) and DXT1, DXT3 and DXT5 blocks. Xbox PVRT supports
  linear and swizzled packed color. Its DXT1 through DXT5 layouts reuse the DDS block
  decoder, including conversion from premultiplied alpha for DXT2 and DXT4.
  [SA Tools XVR reader](https://github.com/X-Hax/sa_tools/blob/master/Libraries/TextureLib/XVR/XvrTexture.cs)
  and [Sonic Riders texture layout](https://github.com/Sewer56/SonicRiders.Index/blob/master/docs/files/template/PVRTTexture.bt)

```sh
picsetgo -o preview.png texture.xvr
picsetgo -palette colors.plt0 -o preview.png texture.tex0
picsetgo -palette colors.gvp -o preview.png texture.gvr
```

In Go, import `formats/all` or the individual format package. Use
`picsetgo.DecodeWithPalette(textureBytes, paletteBytes)` for a separate
palette. In the browser converter, select both files together. Its JavaScript
API also accepts `picsetgoConvert(textureBytes, "png", paletteBytes)`.

## BLP import

Blizzard BLP1 and BLP2 textures share the `.blp` extension. Picsetgo detects
the version from the file signature. It reads JPEG mipmaps with shared headers
and 256-color palettes with 0-, 1-, 4- or 8-bit per-pixel alpha. BLP2 also
supports uncompressed BGRA and DXT1, DXT3, DXT5 and BC5 blocks.
[BLP file format](https://github.com/FernandoS27/WhiteoutLib/blob/master/docs/BLP_FILE_FORMAT_SPECIFICATION.md)

The default import reads the full-resolution image. To extract a smaller
stored mipmap, pass its zero-based index to the CLI or call
`blp.DecodeMipLevel(reader, level)` in Go. The `version`, `pixelFormat`,
`alphaDepth`, `mipmapCount` and `mipmapLevel` metadata describe the texture.

```sh
picsetgo -o texture.png texture.blp
picsetgo -mip-level 1 -o mip1.png texture.blp
```

## DDS import

Picsetgo reads BC1–BC7 as single 2D textures. It supports the DX10 UNORM and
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
mapped 16-bit sRGB preview. [BC6H and BC7 decoder sources and licenses](internal/ddsbptc/README.md)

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
The [DDS metadata adapter](#metadata-api) also inspects array, cubemap and
volume headers.

## Basis Universal import

Open a single 2D ETC1S or UASTC LDR 4×4 texture from a `.basis` or `.ktx2`
file in the CLI or WASM demo. Both support alpha and stored mipmaps.
Pass `-mip-level N` to select a level, with level zero showing the largest
image. ETC1S textures must include their codebooks.

```sh
picsetgo -o preview.png texture.basis
picsetgo -mip-level 2 -o detail.png texture.ktx2
```

[Decoder source and attribution](internal/basiscodec/NOTICE)

## Standalone PKM and ASTC import

Open `.pkm` and `.astc` files directly in the WASM demo or convert them with the CLI:

```sh
picsetgo -o preview.png texture.pkm
picsetgo -o preview.png texture.astc
```

PKM 1.0 stores ETC1. PKM 2.0 also supports ETC2 RGB, 1-bit or 8-bit alpha,
and EAC R11/RG11. In the 8-bit preview, signed EAC maps −1 to 0, zero to 128
and +1 to 255. Standalone ASTC files carry no color profile, so Picsetgo uses
linear LDR decoding. KTX and PVR can also specify sRGB.
[ASTC decoder source and license](internal/texturemobile/astcblock/NOTICE)

## KTX1, VTF and BTI import

The default import reads the largest mipmap. KTX1 supports single 2D textures,
honors `KTXorientation` and preserves native BC6H HDR samples. Packed color
formats include RGB565, RGBA4444 and RGB5_A1. KTX1 also reads ETC1, ETC2
(RGB, punch-through alpha or full alpha), signed and unsigned EAC R11/RG11,
and all 14 ASTC 2D LDR block sizes from 4×4 to 12×12. PVRTC1 accepts RGB and RGBA
at 2 or 4 bits per pixel, including their sRGB variants. Each dimension
must be a power of two for PVRTC1. PVRTC2 supports RGBA at both bitrates,
including sRGB and non-power-of-two dimensions. LATC1 imports as grayscale and LATC2 as grayscale
with alpha, each in signed and unsigned variants. AMD 3Dc X imports as red
and 3Dc XY as red and green. Both use zero for the missing color channels
and opaque alpha. The older ATI 3Dc format `0x8837` carries luminance
and alpha, using the same unsigned layout as LATC2.

VTF reads the first frame, cubemap face or volume slice. ATI1N (BC4) imports
as opaque grayscale. ATI2N (BC5) preserves the two stored channels as red
and green, with blue set to zero and opaque alpha. The importer recognizes
ATI2N/ATI1N IDs 34/35 from Alien Swarm and 37/38 from Source SDK 2013.
These IDs have other meanings across branches. Picsetgo uses the ATI
interpretation when the image resource exactly fits the compressed mip chain.

Titanfall VTF supports unsigned BC6H (66) and BC7 (67). Strata Source VTF 7.6
supports R8 (69), BC7 (70), signed and unsigned BC6H (71/72), BC5 (73) and
BC4 (74). The importer reads raw image data and the `AXC` resource for
Deflate or Zstandard compression. BC6H retains native half-float samples
for HDR processing and OpenEXR export.

BTI supports the same GX pixel and palette formats as TPL.

To convert a texture to PNG, pass its path to the CLI.

```sh
picsetgo -o preview.png texture.ktx
picsetgo -o diffuse.png material.vtf
picsetgo -o sprite.png sprite.bti
```

Import `formats/all` in Go, or select `formats/ktx1`, `formats/vtf` or
`formats/bti` individually. Picsetgo recognizes standalone BTI files by their
header and texture layout. The KTX1 and VTF signatures also work with
`image.Decode` and `image.DecodeConfig` through `formats/stdimage`.

## KTX2 import and export

Picsetgo reads single 2D Khronos textures with Vulkan BC1–BC7, PVRTC1/2, ETC2, EAC, ASTC 2D LDR or
uncompressed 8-bit color. PVRTC1 supports the 2- and 4-bit UNORM and sRGB
formats with power-of-two dimensions. PVRTC2 supports both bitrates and transfer
functions, including textures with non-power-of-two dimensions. Texture levels can be stored as-is or wrapped in
Zstandard or zlib. The default import uses level 0. Pass `-mip-level N` or
call `ktx2.DecodeMipLevel(reader, N)` to select a stored level. BC6H retains
native half-float RGB in `*ktx2.FloatImage` and provides a tone-mapped 16-bit
image preview.

```sh
picsetgo -o preview.png texture.ktx2
picsetgo -mip-level 2 -o mip2.png texture.ktx2
picsetgo -o texture.ktx2 source.png
picsetgo -ktx2-mipmaps 3 -o mipmapped.ktx2 source.png
```

By default, export writes one uncompressed `VK_FORMAT_R8G8B8A8_SRGB` texture with straight
8-bit alpha. When re-exporting a decoded UNORM texture marked as linear BT.709,
the encoder converts its RGB samples to sRGB. `-ktx2-mipmaps N` adds N levels
after the base image, averaging the covered pixels in linear light with
premultiplied alpha. In Go,
import `formats/ktx2` or `formats/all` to register the codec and pass
`*ktx2.EncodeOptions` in `picsetgo.EncodeOptions.FormatOptions` to set the
additional mip count. Set `PVRTC2BPP` to 2 or 4 to use lossy PVRTC2 compression
for every stored level, including partial edge blocks. For example:

```sh
picsetgo -ktx2-pvrtc2-bpp 4 -o texture.ktx2 source.png
```

The decoder supports single 2D textures, including BasisLZ-compressed ETC1S
and UASTC LDR 4×4 stored directly or with Zstandard or zlib compression.

## TPL import and export

Picsetgo reads and writes standard GameCube and Wii Texture Palette Library
files in Pure Go. Supported GX pixel formats include I4, I8, IA4, IA8, RGB565,
RGB5A3, RGBA8, C4, C8, C14X2 and CMPR. Indexed textures support IA8, RGB565
and RGB5A3 palettes. I4 and I8 use intensity for both gray and alpha,
following GX sampling. CMPR uses 1-bit alpha.

```sh
picsetgo -o preview.png textures.tpl
picsetgo -texture-index 1 -mip-level 2 -o mip2.png textures.tpl
picsetgo -o new-texture.tpl source.png
picsetgo -tpl-format cmpr -tpl-mipmaps 3 -o compressed.tpl source.png
picsetgo -tpl-format c8 -tpl-palette rgb5a3 -o indexed.tpl source.png
```

The default import selects texture 0 and mip level 0. `-info-json` reports the
texture count, selected format, mipmap count and GX sampling parameters.
The default export writes one RGBA8 texture, preserving 8-bit RGB and alpha.
Other layouts can reduce precision or quantize the palette. Exports are
limited to 1–1024 pixels per axis for GX compatibility. Mipmap generation
requires both dimensions to be powers of two. `-tpl-mipmaps N` adds N
levels after the base image.

Import `formats/tpl` or `formats/all` to register the format. In Go, use
`tpl.Open` to inspect an archive and select a texture and mip level.
`tpl.EncodeTextures` writes several textures with their own pixel formats,
palettes, mip levels and sampling parameters. The shared export registry
accepts `*tpl.EncodeOptions` for single-texture export. The codec handles
standalone TPL files. Extract textures from U8 or SZS archives before import.

## Current ZX Spectrum SCR limitations

The ZX Spectrum decoder supports standard 6912-byte `.scr` screen dumps with
bitmap and attribute data. FLASH attributes are exposed as two animation frames
for GIF export. Headered snapshots or compressed viewer files are not decoded
yet.

## Contributing

Help is always welcome! Contributions can include new format decoders,
improvements to existing decoders, tests, documentation, bug reports, test images and
feature suggestions.

## Testing

Run `go test ./...` for the host platform or `go test -race ./...` for
concurrency checks. With cgo enabled, the [native preview tests](docs/testing.md#bounded-previews)
require a C compiler, `pkg-config` and development files for libjpeg and
libpng 1.6. Use `CGO_ENABLED=0 go test ./...` for the pure Go suite.

The [WebAssembly and browser tests](docs/testing.md#browser-converter)
run separately. The bridge tests use Node.js. The browser integration test
uses headless Chromium on Linux.
See [Testing picsetgo](docs/testing.md) for coverage and fuzzing commands.

Real NewIcon/GlowIcon and DDS regression files are compared with independent
image references. Their pinned sources, licenses and reference-generation
instructions are documented in [the regression corpus](testimgs/regression/README.md).
The Go tests use the committed files without network or Python dependencies.
Sources and license status for the formerly ignored test images are documented in
[testimgs/SOURCES.md](testimgs/SOURCES.md).

## License

picsetgo is released under the MIT License. See [LICENSE](LICENSE).

## Format references

- Atari 8-bit GR0/ASC/SCR (Mad Studio Graphics 0): https://recoil.sourceforge.net/formats.html
- Atari 8-bit character patterns and internal screen codes: https://www.atariarchives.org/c3ba/appendixa.php
- Amiga IFF/ILBM, HAM, EHB, masks, ByteRun1: https://wiki.amigaos.net/wiki/ILBM_IFF_Interleaved_Bitmap
- Amiga IFF/ANIM, including the ANIM-7 and ANIM-8 appendices: https://wiki.amigaos.net/wiki/ANIM_IFF_CEL_Animations
- Atari ST VDAT-compressed ILBM implementation reference: https://codebrowser.dev/kde/kimageformats/src/imageformats/chunks.cpp.html#2474
- Amiga IFF/ACBM: https://wiki.amigaos.net/wiki/ACBM_IFF_Amiga_Continuous_Bitmap
- Electronic Arts IFF 85: https://amiga.net.au/files/Tech_Amiga/Commodore_EA_IFF_85_Standard.pdf
- Atari ST DEGAS, NEOchrome, and GEM IMG overview: https://www.atari-wiki.com/index.php?title=ST_Picture_Formats
- Amiga Workbench icons / DiskObject: https://wiki.amigaos.net/wiki/Icon_Library
- Amiga icon serialization and NewIcons: https://github.com/aros-development-team/AROS/tree/master/workbench/libs/icon
- Amiga GlowIcon reference decoder: https://github.com/jsummers/deark/blob/master/modules/amigaicon.c
- AmigaOS 4 ARGB icon layout and zlib compression. [Peter Keunecke's IconLib](https://aminet.net/package/util/libs/IconLib_46.4) and [AROS DiskObject reader and writer](https://github.com/aros-development-team/AROS/blob/master/workbench/libs/icon/diskobj35io.c)
- Amiga PNG icons and selected states. [AROS PNG icon reader and writer](https://github.com/aros-development-team/AROS/blob/master/workbench/libs/icon/diskobjPNGio.c)
- C64 KoalaPainter: https://www.c64-wiki.com/wiki/Koala_Painter
- C64 Advanced Art Studio: https://www.c64-wiki.com/wiki/Advanced_Art_Studio
- BMP / BITMAPINFOHEADER and RGB bitfields: https://learn.microsoft.com/en-us/windows/win32/api/wingdi/ns-wingdi-bitmapinfoheader
- BMP / BITMAPCOREHEADER (12-byte header): https://learn.microsoft.com/en-us/windows/win32/api/wingdi/ns-wingdi-bitmapcoreheader
- BMP / BITMAPV4HEADER, color masks, and alpha: https://learn.microsoft.com/en-us/windows/win32/api/wingdi/ns-wingdi-bitmapv4header
- BMP / BITMAPV5HEADER and color-profile metadata: https://learn.microsoft.com/en-us/windows/win32/api/wingdi/ns-wingdi-bitmapv5header
- BMP / RLE4 and RLE8 compression: https://learn.microsoft.com/en-us/windows/win32/gdi/bitmap-compression
- DIB top-down and bottom-up orientation: https://learn.microsoft.com/en-us/windows/win32/directshow/top-down-vs--bottom-up-dibs
- Softimage PIC channel packets and scanline compression. [OpenImageIO Softimage reader](https://github.com/AcademySoftwareFoundation/OpenImageIO/blob/main/src/softimage.imageio/softimageinput.cpp) and [KDE PIC codec](https://github.com/KDE/kimageformats/blob/master/src/imageformats/pic.cpp)
- Windows CUR directory and hotspot fields. [Microsoft Windows SDK Programmer’s Reference, Volume 4](https://www.bitsavers.org/pdf/microsoft/windows_3.1/Microsoft_Windows_3.1_SDK_1992/PC30211-0492_Programmers_Reference_Volume_4_199204.pdf#page=24)
- Windows ANI frame order, tick rates and embedded cursor files. [Microsoft Multimedia Data Standards Update, ACON](https://www.mmsp.ece.mcgill.ca/Documents/AudioFormats/WAVE/Docs/RIFFNEW.pdf#page=9)
- Windows ICO directory, doubled DIB height, and AND/XOR masks: https://devblogs.microsoft.com/oldnewthing/20101018-00/?p=12513
- Windows ICO 32-bit alpha and legacy transparency: https://devblogs.microsoft.com/oldnewthing/20101021-00/?p=12483
- Photoshop container, compression and composite colors. [Adobe file format specification](https://www.adobe.com/devnet-apps/photoshop/fileformatashtml/), [psd-tools reference decoder](https://github.com/psd-tools/psd-tools), and [go-images/psd v0.1.0](https://github.com/go-images/psd/tree/v0.1.0) ([BSD-3-Clause license](docs/licenses/go-images-psd-LICENSE))
- PNG file format and decoder. [W3C PNG specification](https://www.w3.org/TR/png-3/) and [Go PNG decoder](https://pkg.go.dev/image/png)
- Windows ICO PNG image entries: https://devblogs.microsoft.com/oldnewthing/20101022-00/?p=12473
- Apple ICNS standard and Retina sizes and `iconutil`. [Apple's high-resolution icon guidelines](https://developer.apple.com/library/archive/documentation/GraphicsAnimation/Conceptual/HighResolutionOSX/Optimizing/Optimizing.html)
- Apple ICNS classic icon data and transparency masks. [libicns image reader](https://raw.githubusercontent.com/kornelski/libicns/master/src/icns_image.c) and [macOS compatibility tests](https://relikd.github.io/icns-analysis/results/)
- Apple ICNS container, embedded PNG and JPEG 2000, and interoperability tests. [Pillow ICNS plugin](https://pillow.readthedocs.io/en/stable/_modules/PIL/IcnsImagePlugin.html)
- PCX: https://www.fileformat.info/format/pcx/egff.htm
- TGA/TARGA: http://www.paulbourke.net/dataformats/tga/
- DDS: https://learn.microsoft.com/en-us/windows/win32/direct3ddds/dx-graphics-dds-pguide
- DDS BC1/BC2/BC3 blocks and alpha: https://learn.microsoft.com/en-us/windows/win32/direct3d10/d3d10-graphics-programming-guide-resources-block-compression
- DDS BC4/BC5, BC6H and BC7. [Microsoft BC formats](https://learn.microsoft.com/en-us/windows/win32/direct3d11/texture-block-compression-in-direct3d-11)
- DDS DX10 header: https://learn.microsoft.com/en-us/windows/win32/direct3ddds/dds-header-dxt10
- DDS luminance and alpha masks, FourCC values and premultiplied DXT2/DXT4. [DDS_PIXELFORMAT](https://learn.microsoft.com/en-us/windows/win32/direct3ddds/dds-pixelformat) and [DDS texture layout](https://learn.microsoft.com/en-us/windows/win32/direct3ddds/dds-file-layout-for-textures)
- DDS legacy block-compression FourCCs and channel layouts. [Microsoft DirectXTex DDS reader](https://github.com/microsoft/DirectXTex/blob/main/DirectXTex/DirectXTexDDS.cpp) and [AMD Compressonator swizzle aliases](https://github.com/GPUOpen-Tools/compressonator/blob/095a143ad8cfbf9ed5afa4ea63c735bfd0fd04dd/applications/_plugins/common/atiformats.cpp#L720-L761)
- DXGI formats: https://learn.microsoft.com/en-us/windows/win32/api/dxgiformat/ne-dxgiformat-dxgi_format
- PKM header and ETC/EAC format identifiers. [Ericsson ETCPACK](https://github.com/Ericsson/ETCPACK/blob/master/source/etcpack.cxx)
- ASTC block layout and LDR profiles. [Khronos ASTC specification](https://github.com/KhronosGroup/DataFormat/blob/main/astc.txt)
- KTX1 byte order, pixel layout and orientation. [Khronos KTX 1.0 specification](https://registry.khronos.org/KTX/specs/1.0/ktxspec.v1.html)
- KTX1 LATC and 3Dc identifiers and channel layouts. [Khronos EXT_texture_compression_latc](https://registry.khronos.org/OpenGL/extensions/EXT/EXT_texture_compression_latc.txt) and [AMD_compressed_3DC_texture](https://registry.khronos.org/OpenGL/extensions/AMD/AMD_compressed_3DC_texture.txt)
- KTX1 and KTX2 PVRTC format identifiers. [OpenGL ES PVRTC](https://registry.khronos.org/OpenGL/extensions/IMG/IMG_texture_compression_pvrtc.txt), [OpenGL ES PVRTC2](https://registry.khronos.org/OpenGL/extensions/IMG/IMG_texture_compression_pvrtc2.txt), [OpenGL ES sRGB variants](https://registry.khronos.org/OpenGL/extensions/EXT/EXT_pvrtc_sRGB.txt) and [Vulkan PVRTC formats](https://docs.vulkan.org/refpages/latest/refpages/source/VK_IMG_format_pvrtc.html)
- ATI 3Dc luminance and alpha layout in KTX1. [Mesa format mapping](https://github.com/notaz/mesa/blob/master/src/mesa/main/texcompress.c#L492-L494)
- VTF headers and resource dictionary. [Valve Source SDK](https://github.com/ValveSoftware/source-sdk-2013/blob/master/src/public/vtf/vtf.h)
- VTF ATI1N and ATI2N format identifiers across PC engine branches. [Valve ImageFormat enumeration](https://github.com/ValveSoftware/source-sdk-2013/blob/master/src/public/bitmap/imageformat.h) and [srctools VTF format mapping](https://github.com/TeamSpen210/srctools/blob/2f15a30c9ffeebe75e4887735354d70a97c43e93/src/srctools/vtf.py#L180-L191)
- Titanfall and Strata Source VTF formats and auxiliary compression. [SourcePP image format IDs](https://github.com/craftablescience/sourcepp/blob/c2384d65e6f03fa013609bd4e9cba0a426be25bd/include/vtfpp/ImageFormats.h#L70-L82), [SourcePP VTF reader](https://github.com/craftablescience/sourcepp/blob/c2384d65e6f03fa013609bd4e9cba0a426be25bd/src/vtfpp/VTF.cpp) and [Strata 7.6 reference textures used for pixel checks](https://gamebanana.com/mods/458075)
- KTX2 container, mip level index, data format descriptor and supercompression. [Khronos KTX 2.0 specification](https://registry.khronos.org/KTX/specs/2.0/ktxspec.v2.html)
- KTX2 Vulkan pixel and block formats. [Vulkan `VkFormat` reference](https://registry.khronos.org/VulkanSC/specs/1.0-extensions/man/html/VkFormat.html)
- KTX2 reference tools and validation. [Khronos KTX-Software](https://github.com/KhronosGroup/KTX-Software)
- ZX Spectrum screen memory: https://worldofspectrum.org/faq/reference/48kreference.htm
- GIF89a: https://www.w3.org/Graphics/GIF/spec-gif89a.txt
- JPEG XL codestream and container standards. [ISO/IEC 18181 series](https://jpeg.org/jpegxl/workplan.html)
- JPEG XL bitstreams and reference-decoded images. [libjxl conformance corpus](https://github.com/libjxl/conformance)
- JPEG XL Pure Go decoder source. [gojxl v0.2.0](https://github.com/bdrtr/gojxl/tree/v0.2.0)
- JPEG XR image coding and Annex A container. [ITU-T T.832 (2019)](https://www.itu.int/rec/T-REC-T.832-201906-I/en)
- JPEG XR conformance test suite used for decoder validation. [ITU-T T.834 (2010)](https://www.itu.int/rec/T-REC-T.834-201001-S/en)
- JPEG XR independent reference software. [ITU-T T.835 (2016)](https://www.itu.int/rec/T-REC-T.835-201608-I/en)
- Microsoft JPEG XR reference implementation. [jxrlib](https://github.com/mircomir/jxrlib)
- DOS EPS headers and EPSI previews. [Adobe Encapsulated PostScript File Format Specification 3.0, sections 5 and 6](https://printtechnologies.org/standards/files/epsf_spec_v3_0.pdf#page=24)
- Krita document archive and embedded canvas image. [Krita manual](https://docs.krita.org/en/general_concepts/file_formats/file_kra.html)
- OpenRaster archive and layer stack. [File layout](https://www.openraster.org/baseline/file-layout-spec.html) and [layer stack specification](https://www.openraster.org/baseline/layer-stack-spec.html)
- OpenRaster import and export implementation used for interoperability testing. [GIMP OpenRaster plug-in](https://github.com/GNOME/gimp/blob/master/plug-ins/python/file-openraster.py)
- NetPBM PBM/PGM/PPM/PAM: https://netpbm.sourceforge.net/doc/
- QOI: https://qoiformat.org/qoi-specification.pdf
- Farbfeld: https://git.suckless.org/farbfeld/file/FORMAT.html
- Radiance RGBE and XYZE headers, orientations and scanline encodings. [Radiance File Formats](https://floyd.lbl.gov/radiance/refer/filefmts.pdf) and [Radiance scanline implementation](https://github.com/NatLabRockies/Radiance/blob/master/src/common/color.c)
- TIFF reader and writer. [Go TIFF package](https://pkg.go.dev/golang.org/x/image/tiff)
- JPEG decoding and encoding. [Go JPEG package](https://pkg.go.dev/image/jpeg)
- PlayStation TIM: [Sony File Formats, chapter 3](https://psx.arthus.net/sdk/Psy-Q/DOCS/Devrefs/Filefrmt.pdf#page=182)
- PlayStation 2 TIM2: [Original specification and reference reader](https://github.com/GirianSeed/tim2)
- Sony GIM 1.00 image and palette blocks, pixel order and DXT variants. [GJConv GIM implementation](https://github.com/pionome/GJConv/tree/4b83b2fc7619ef8004542b4a87ae948bb3fee5f1/GJ.IO/Formats/Gim) and [GimConv sample files and hex dumps used for pixel tests](https://www.psdevwiki.com/ps3/Talk:GimConv)
- Dreamcast PVR texture layouts and external PVP palettes. [Dreamcast PVRT header](https://wulinshu.com/wiki/PVR/) and [PuyoTools PVR texture and palette readers](https://github.com/nickworonekin/puyotools/tree/62118d22d06ca19c66e8d97cb14358ffd2be1df1/src/PuyoTools.Core/Textures/Pvr)
- PowerVR v2 and v3 containers. [Imagination legacy PVR specification](https://powervr-graphics.github.io/WebGL_SDK/WebGL_SDK/Documentation/Specifications/PVR%20File%20Format.Specification.Legacy.pdf) and [PVR v3 header specification](https://docs.imgtec.com/specifications/pvr-file-format-specification/html/topics/pvr-header-format.html)
- PowerVR SDK legacy DXT and DXGI format IDs. [Imagination SDK legacy format definitions](https://github.com/powervr-graphics/Native_SDK/blob/master/framework/PVRCore/textureio/FileDefinesPVR.h)
- PVRTC1 and PVRTC2 addressing, modulation, interpolation and local palettes. [Khronos Data Format specification](https://github.com/KhronosGroup/DataFormat/blob/main/pvrtc.txt) and [Imagination's SDK decoder used for reference pixel values](https://github.com/powervr-graphics/Native_SDK/blob/master/framework/PVRCore/texture/PVRTDecompress.cpp)
- PVR files and reference PNGs used for interoperability checks in rom-properties. [Dreamcast](https://github.com/GerbilSoft/rom-properties/tree/75ffdfbfe739f09a43ceb5eae0011bdb73036a50/src/libromdata/tests/img/ImageDecoder_data/PVR), [PowerVR v2](https://github.com/GerbilSoft/rom-properties/tree/75ffdfbfe739f09a43ceb5eae0011bdb73036a50/src/libromdata/tests/img/ImageDecoder_data/PowerVR2) and [PowerVR v3](https://github.com/GerbilSoft/rom-properties/tree/75ffdfbfe739f09a43ceb5eae0011bdb73036a50/src/libromdata/tests/img/ImageDecoder_data/PowerVR3)
- SGI RGB channel planes, 16-bit samples and RLE row tables. [Paul Haeberli's SGI Image File Format](https://paulbourke.net/dataformats/sgirgb/sgiversion.html). The [SGI test files](formats/sgi/testdata/) were generated with [Pillow](https://pillow.readthedocs.io/en/stable/_modules/PIL/SgiImagePlugin.html) and [ImageMagick](https://github.com/ImageMagick/ImageMagick/blob/main/coders/sgi.c).
- Sun Raster row alignment, color maps and byte-encoded RLE. [Sun rasterfile manual](https://www.cs.cmu.edu/~maxwell/misc/vascHelpPages/sunRasterFormat.html). The [Sun Raster test files](formats/sunras/testdata/) were generated with [Netpbm pnmtorast](https://netpbm.sourceforge.net/doc/pnmtorast.html) and [ImageMagick](https://github.com/ImageMagick/ImageMagick/blob/main/coders/sun.c).
- Blizzard BLP1 and BLP2 headers, mipmap offsets, JPEG, palettes and block compression. [WhiteoutLib BLP format documentation](https://github.com/FernandoS27/WhiteoutLib/blob/master/docs/BLP_FILE_FORMAT_SPECIFICATION.md)
- GameCube/Wii BTI header, palette and image offsets. [BTI layout](https://mariogalaxy.org/wiki/BTI)
- Wii TEX0 texture sections. [TEX0 layout](https://mkwiiki.org/wiki/TEX0_%28File_Format%29) and [RiiStudio sample texture](https://github.com/snailspeed3/RiiStudio/blob/c5a7cd8d5e06c39d277d80f8c8514e3c44621836/source/gctex/tests/objects.tex0)
- Sega GVR textures and companion GVP palettes. [PuyoTools GVR readers](https://github.com/nickworonekin/puyotools/tree/62118d22d06ca19c66e8d97cb14358ffd2be1df1/src/PuyoTools.Core/Textures/Gvr) and [rom-properties GVR reference images](https://github.com/GerbilSoft/rom-properties/tree/75ffdfbfe739f09a43ceb5eae0011bdb73036a50/src/libromdata/tests/img/ImageDecoder_data/GVR)
- Sega XVR and Xbox PVRT layouts. [SA Tools XVR reader](https://github.com/X-Hax/sa_tools/blob/master/Libraries/TextureLib/XVR/XvrTexture.cs) and [Sonic Riders binary template](https://github.com/Sewer56/SonicRiders.Index/blob/master/docs/files/template/PVRTTexture.bt)
- GameCube/Wii TPL container and GX texture layout. [libogc loader](https://github.com/devkitPro/libogc/blob/master/libogc/tpl.c), [GX texture constants and limits](https://github.com/devkitPro/libogc/blob/master/gc/ogc/gx.h) and [Dolphin texture decoder](https://github.com/dolphin-emu/dolphin/blob/2509/Source/Core/VideoCommon/TextureDecoder_Generic.cpp)
- TPL interoperability and external conversion. [BrawlCrate](https://github.com/soopercool101/BrawlCrate) and [Wiimms Image Tool](https://szs.wiimm.de/wimgt/)
- Sixel: https://vt100.net/docs/vt3xx-gp/chapter14.html
- Wireless Bitmap Type 0 header, dimensions and raster layout. [WAP-237-WAEMT, §4](https://www.openmobilealliance.org/tech/affiliates/wap/wap-237-waemt-20010515-a.pdf) and [IANA media type registration](https://www.iana.org/assignments/media-types/image/vnd.wap.wbmp)
- XBM X10 and X11 bitmap layouts and cursor hotspots. [Xlib bitmap documentation](https://xorg.freedesktop.org/archive/X11R7.5/doc/man/man3/XReadBitmapFileData.3.html) and [libX11 bitmap reader](https://github.com/mirror/libX11/blob/master/src/RdBitF.c)
- [XPM format](https://www.x.org/docs/XPM/xpm.pdf) and [X.Org color database license](docs/licenses/xorg-rgb-COPYING)
- X11 Window Dump version 7 header and colormap layout, plus packed and planar pixel storage. [XWDFile.h](https://sources.debian.org/src/x11proto-core/7.0.7-2/XWDFile.h/) and [libX11 image code](https://github.com/mirror/libX11/blob/master/src/ImUtil.c)
