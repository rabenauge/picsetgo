# Command-line guide

[PicSetGo](../README.md) · [Documentation](README.md)

Build the [CLI](getting-started.md) and run `picsetgo -help` for the flags included in your build. From the repository root, use `go run ./cmd/picsetgo` in place of `picsetgo`.

## Load and save an image

```sh
picsetgo -info photo.jpg
picsetgo -o preview.png photo.jpg
picsetgo -o scan.png scan.jls
picsetgo -metadata-json proof.sct
picsetgo -metadata-policy preserve -o render.png render.pxr
picsetgo -tga-rle -o texture.tga texture.png
picsetgo -o texture.dds texture.png
picsetgo -dds-compression bc7 -dds-mipmaps 3 -o material.dds material.ktx2
picsetgo -gnf-compression bc5 -gnf-mipmaps 3 -o normals.gnf normals.png
picsetgo -gnf-compression bc7 -o albedo.gnf albedo.png
picsetgo -bntx-name terrain -bntx-mipmaps 3 -o terrain.bntx terrain.png
picsetgo -jpeg-quality 90 -o photo.jpg source.png
```

PicSetGo detects input by content. The output extension selects an encoder unless you set `-format`. Use a separate output path to keep the original file. See [format support](formats/README.md) for codec options and limitations.

Use `-metadata-json` for [JPEG-LS](formats/jpegls.md) comments and the
NEAR parameter or the title of a [Scitex CT](formats/scitex.md) print.
PNG conversion maps CMYK to RGB. Both input formats are read-only.

For [Pixar Raster](formats/pxr.md), `-metadata-json` reports the file header
and image label. PNG export uses the display range for 12-bit pictures.

Run `picsetgo -import-report source.png` to [check for import losses](import-reports.md) without writing an image.
Run `picsetgo -pixel-report -o photo.jpg source.png` to check the output.
See [pixel loss reports](pixel-reports.md) for JSON and strict verification.

## Convert animations

```sh
picsetgo -animation all -o motion.apng testimgs/gif/disposal-transparent.gif
picsetgo -metadata-policy preserve -strict-pixels -o motion.webp motion.apng
picsetgo -webp-low-memory -o stream.webp motion.apng
picsetgo -webp-quality 85 -o compact.webp motion.apng
picsetgo -animation first -o still.webp motion.webp
```

Use `-format apng` to write an animation with a `.png` suffix. The `png`
encoder always writes a still. WebP defaults to lossless 8-bit frames.
For lossless stills and animations, `-webp-low-memory` reduces encoder
memory use and can increase file size. It requires `-webp-quality 0` or
omitting the quality flag. Use `-webp-fast` for faster lossless encoding
with potentially larger output. It requires quality zero and cannot be
combined with `-webp-low-memory`.
The default `-animation auto` keeps playback when the target supports it.
APNG, animated WebP and [eligible GIF snapshots](formats/gif.md#export-palettes-and-frame-sizes) can store changed rectangles automatically.
Use `-metadata-json` to inspect the saved frame sizes and offsets.
For a separate APNG poster, use `-entry 0` to export the poster alone.

## JSON sidecars and batches

```sh
picsetgo -export-metadata-json -o backup.json photo.png
picsetgo -import-metadata-json backup.json -o restored.png photo.png
picsetgo -metadata-batch -recursive -metadata-glob '*.png' -metadata-json photos > inventory.jsonl
picsetgo -metadata-batch -recursive -metadata-glob '*.png' -set-author Ada -o credited photos
```

Single-file imports edit in place unless you give `-o`. Batch writes
require a separate directory and skip existing files with an error.
For XMP, use `-export-metadata-xmp -o photo.xmp` or
`-import-metadata-xmp auto -xmp-conflict keep -o edited.jpg` before the
input name. Conflicts stop imports by default.

See [sidecar contents, privacy and batch errors](metadata/sidecars.md).

## Compare metadata

```sh
picsetgo -metadata-diff original.jpg public.webp
picsetgo -metadata-diff-json motion.apng motion.webp > comparison.json
```

The first file is the original. Each row reports a preserved, changed,
lost or added value. Both commands are read-only and take exactly two
files. Differences are a successful result. Errors reading either file
return a nonzero exit status. Reports can include personal information.
See [comparison scope and JSON](metadata/api.md#compare-two-files).

## List and export collection entries

Use zero-based indices from `-collection`. Listing and entry inspection read
headers without rendering pixels. Use a separate output for entry edits.

```sh
picsetgo -o layout.png layout.bclim
picsetgo -collection atlas.gxt
picsetgo -texture-index 1 -mip-level 1 -o sprite.png atlas.gxt
picsetgo -o menu.png menu.bflim
picsetgo -collection scene.gtx
picsetgo -texture-index 1 -mip-level 1 -o surface.png scene.xtx
picsetgo -mip-level 1 -o small.png surface.txtr
picsetgo -collection scene.ctpk
picsetgo -texture-index 1 -mip-level 1 -o detail.png scene.ctpk
picsetgo -collection materials.bntx
picsetgo -texture-index 1 -mip-level 2 -o mip.png materials.bntx
picsetgo -collection stereo.mpo
picsetgo -entry 1 -o view.png stereo.mpo
picsetgo -entry 0 -fits-bitpix -32 -metadata-policy preserve -o stack.fits stack.xisf
picsetgo -entry 5 -metadata-json planets.ser
picsetgo -o sky.png sky.fits.gz
picsetgo -collection mosaic.fits.fz
picsetgo -collection sky.fits
picsetgo -entry 0 -metadata-json sky.fits
picsetgo -entry 0 -o sky.png sky.fits
picsetgo -collection scan.tiff
picsetgo -entry 1 -info-json scan.tiff
picsetgo -entry 1 -metadata-json scan.tiff
picsetgo -entry 1 -metadata-policy preserve -o page.png scan.tiff
picsetgo -entry 1 -set-title "Second page" -o edited.tiff scan.tiff
picsetgo -entry 1 -set-metadata dpi=300:150 -o edited.dcx scan.dcx
picsetgo -entry 2 -set-metadata frameDuration=120 -o edited.gif clip.gif
picsetgo -export-all -format png -o icons.zip app.ico
```

For [TIFF and BigTIFF](formats/tiff.md), each main directory is a page.
Use `-entry 1 -metadata-json` for the second page. Metadata edits preserve
the source variant. Encoding a new TIFF writes classic TIFF.

For [FITS](formats/fits.md), `-entry` counts images and planes. The
`fits.hdu` field also counts skipped tables and empty units. PNG export
uses the 16-bit display range described in the FITS guide.

For [SER](formats/ser.md), each entry selects a frame. For [XISF](formats/xisf.md),
it selects an image. [FITS export](formats/fits.md#export) accepts
`-fits-bitpix` values 0 (automatic), 8, 16, 32, 64, -32 and -64. Negative
values select floating point. FITS output is uncompressed.

The ZIP contains numbered files starting at `00000`. It uses the chosen
encoder's options and omits optional source metadata. Use a single entry
with `-metadata-policy` to transfer metadata during conversion. Use `-mip-level` to open a smaller [TXTR](formats/textures/nintendo.md) image. For [GTX and XTX](formats/textures/nintendo.md), [GXT](formats/textures/gxt.md), [CTPK](formats/textures/3ds.md), [GNF](formats/textures/gnf.md), [BNTX](formats/textures/bntx.md)
and [TPL](formats/textures/tpl.md), you can also select a texture and level
with `-texture-index` and `-mip-level`. Use `-entry` for a specific BNTX array
layer or a cube face in BNTX or GNF.

## Terminal preview

Use `-preview` in a Sixel-capable terminal to display the image. The preview
preserves the aspect ratio, fits within 320 × 240 pixels and leaves smaller
images at their original size. Animations use their primary image.

```bash
picsetgo -preview input.kra
picsetgo -preview -o output.png input.iff
picsetgo -format sixel -o output.six input.qoi
```

With `-preview` alone, PicSetGo reads the image and writes the Sixel stream to
stdout. With `-o` or `-format`, it also saves the requested export and previews
that result. Status and warnings go to stderr. `-info` still suppresses the
file export, and the JSON options retain their existing precedence.

Sixel output uses up to 256 palette colors and RGB percentages. Alpha below
128 leaves the terminal background visible. Import `formats/sixel` or
`formats/all` to use the encoder through the shared Go export API.
[DEC Sixel programming reference](https://vt100.net/docs/vt3xx-gp/chapter14.html)

## CLI diagnostics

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

## Metadata commands

Read [source metadata](metadata/reading.md) without decoding the image. [Edit or copy fields](metadata/editing.md), [remove private information](metadata/privacy.md) or [transfer metadata during conversion](metadata/transfer.md). A conversion and an edit of the original container are separate operations.

```sh
picsetgo -metadata photo.jpg
picsetgo -set-title "North Sea" -o titled.jpg photo.jpg
picsetgo -metadata-policy preserve -o copy.png photo.jpg
```

See [capabilities](capabilities.md) to query the linked codecs and metadata adapters.

## EXIF display orientation

Use `-auto-orient` for a JPEG, MPO, TIFF, PNG or WebP preview or single export.
The default keeps stored pixels. Metadata-only edits leave pixels untouched.
See [display orientation](previews.md#exif-display-orientation).

```sh
picsetgo -auto-orient -o upright.png photo.jpg
picsetgo -entry 1 -auto-orient -o page.png scan.tiff
picsetgo -entry 1 -auto-orient -o view.png stereo.mpo
```

### Native metadata

Use `-entry 1 -set-title Right -o updated.mpo stereo.mpo` for one MPO
view. Use `-pvr-blocks` for [PowerVR v3 records](metadata/textures.md).
Apply changes with `-native-metadata changes.json -o updated.pvr source.pvr`.
Native edits require a separate output. For Workbench DiskObjects, use
`-set-metadata stackSize=8192`, `positionX` or `positionY`.

### Stored thumbnails and previews

Use `picsetgo -embedded thumbnail:160x120 -o small.png photo.jpg` or
`picsetgo -embedded mipmap:64x64 -o level.png texture.dds`. Select one of
`thumbnail`, `preview`, `icon`, `mipmap` or `any`. Omit the size to select the
smallest matching [collection entry](collections.md#embedded-images).
Use `-metadata-json` for document, layer and stored preview information.

For Amiga and Atari palettes, C64 and ZX Spectrum screen attributes use
`-native-metadata changes.json -o copy input`. See [native patch examples](metadata/editing.md#native-colors-and-screen-attributes).
