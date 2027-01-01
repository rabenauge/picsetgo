# PicSetGo

[![Latest tagged release](https://img.shields.io/github/v/tag/rabenauge/picsetgo?sort=semver&label=release)](https://github.com/rabenauge/picsetgo/tags)
[![Minimum Go version](https://img.shields.io/github/go-mod/go-version/rabenauge/picsetgo)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)
[![Go tests](https://github.com/rabenauge/picsetgo/actions/workflows/tests.yml/badge.svg?branch=main&event=push)](https://github.com/rabenauge/picsetgo/actions/workflows/tests.yml)
[![Documentation checks](https://img.shields.io/github/actions/workflow/status/rabenauge/picsetgo/docs.yml?branch=main&label=docs)](https://github.com/rabenauge/picsetgo/actions/workflows/docs.yml)

[![Go Reference](https://pkg.go.dev/badge/github.com/rabenauge/picsetgo.svg)](https://pkg.go.dev/github.com/rabenauge/picsetgo)
[![CLI guide](https://img.shields.io/badge/CLI-guide-475569)](docs/cli.md)
[![Metadata API](https://img.shields.io/badge/metadata-API-0F766E)](docs/metadata/api.md)
[![WebAssembly demo](https://img.shields.io/badge/WebAssembly-demo-654FF0)](https://rabenauge.github.io/picsetgo/)

**Read the past. Preserve the present. Convert for the future.**

PicSetGo is a Go library, command-line tool and WebAssembly converter for
**loading and saving images, exploring image collections and managing metadata**.
It brings modern image formats, professional graphics files, GPU textures
and historical computer graphics into one API.

<!-- format-counts -->
[![Import: 89 format keys](https://img.shields.io/badge/import-89%20keys-0369A1)](docs/formats/README.md)
[![Export: 34 format keys](https://img.shields.io/badge/export-34%20keys-0F766E)](docs/formats/README.md)
<!-- /format-counts -->

These counts cover the default build. Each format key counts once, even
when it covers several variants. For example,
`jpeg` imports both standard JPEG and [Ultra HDR JPEG](docs/formats/jpeg.md#ultra-hdr).
The import count includes `apng` through the PNG decoder and [`xyze`](docs/formats/radiance.md) through the
Radiance decoder and excludes [HEIC](docs/formats/heic.md), which requires
the optional libheif build.

[Try it in your browser](https://rabenauge.github.io/picsetgo/) ·
[Documentation](docs/README.md) ·
[Format support](docs/formats/README.md) ·
[Changelog](Changelog.md)

## Project

PicSetGo is used by the [Mischmasch](https://mischmasch.app/) file manager
and PixelEdith, a pixel art tool.

## What you can do

- **Load images** from files, byte slices and streams. Identify the format by
  content, set memory limits, request previews and
  [check for import losses](docs/import-reports.md).
- **Save images** through a shared encoder API. Choose an output format and
  control options such as JPEG quality, bit depth and animation playback.
  [Check for pixel loss](docs/pixel-reports.md) before saving.
- **Explore collections** one entry at a time. Select a TIFF page, an icon
  size, an animation frame, an OpenRaster layer or a texture mip level.
- **Manage metadata** without re-encoding pixels. Inspect, edit and transfer
  supported fields, work with ICC profiles and remove sensitive information.
- **Inspect original graphics data** such as HDR samples, Amiga color registers,
  bitplane layouts and texture compression details.

## Format families

| Family | Examples |
| --- | --- |
| Photography and web | [JPEG](docs/formats/jpeg.md) and [Ultra HDR JPEG](docs/formats/jpeg.md#ultra-hdr), [JPEG-LS](docs/formats/jpegls.md), [MPO stereo pairs](docs/formats/mpo.md), [PNG and APNG](docs/formats/png.md), [GIF](docs/formats/gif.md), [WebP](docs/formats/webp.md), [AVIF](docs/formats/avif.md), [camera RAW previews](docs/formats/camera-raw.md) |
| Astronomy | [FITS](docs/formats/fits.md) import and export, gzip and tiled FITS input, [PixInsight XISF](docs/formats/xisf.md) images and [SER](docs/formats/ser.md) video frames |
| Documents and HDR | [TIFF and BigTIFF](docs/formats/tiff.md), [DCX](docs/formats/dcx.md), [Scitex CT](docs/formats/scitex.md), [Pixar Raster](docs/formats/pxr.md), [Photoshop](docs/formats/photoshop.md), [OpenRaster](docs/formats/openraster.md), [OpenEXR](docs/formats/openexr.md), [Radiance](docs/formats/radiance.md), [PHM](docs/formats/netpbm.md#phm-import) |
| Icons and cursors | [ICO, CUR and ANI](docs/formats/windows-icons.md), [ICNS](docs/formats/apple-icons.md), [Amiga Workbench](docs/formats/retro/amiga-icons.md) |
| Games and textures | [TGA](docs/formats/tga.md), [DDS](docs/formats/textures/dds.md) and [PS4 GNF](docs/formats/textures/gnf.md) (RGBA8 and BC1–BC7 import and export), [KTX2](docs/formats/textures/ktx2.md), [Basis Universal](docs/formats/textures/basis.md), [PlayStation TIM](docs/formats/textures/playstation.md), [Vita GXT](docs/formats/textures/gxt.md), [Nintendo GTX, BFLIM, XTX and TXTR](docs/formats/textures/nintendo.md), [Nintendo TPL](docs/formats/textures/tpl.md), [3DS BCLIM and CTPK](docs/formats/textures/3ds.md), [Switch BNTX](docs/formats/textures/bntx.md) |
| Retro graphics | [Amiga IFF](docs/formats/retro/amiga.md) (ILBM, ACBM, PBM, ANIM, [RGB8, RGBN and DEEP](docs/formats/retro/amiga.md#rgb8-rgbn-and-deep)), [MacPaint](docs/formats/retro/macpaint.md), [Atari](docs/formats/retro/atari.md), [Commodore 64](docs/formats/retro/c64.md), [ZX Spectrum](docs/formats/retro/zx-spectrum.md) |

The [full format table](docs/formats/README.md) lists decoding, encoding,
collection access and metadata operations separately. It is generated from
the same registries that applications can query at runtime.

## Get started

### In the browser

[Open the converter](https://rabenauge.github.io/picsetgo/), choose a file
and select an output format. Processing stays in your browser. Review the
metadata before downloading. The default **Preserve** policy can retain
location data and camera serial numbers.

The [WebAssembly guide](docs/wasm.md) shows how to embed the converter
or use its worker from your own interface.

### On the command line

With Go 1.27.5 or newer, run these commands from a checkout of this repository.
The examples use a four-frame GIF included in the test images.

```sh
go build -o picsetgo ./cmd/picsetgo
./picsetgo -info testimgs/gif/disposal-opaque.gif
./picsetgo -collection testimgs/gif/disposal-opaque.gif
./picsetgo -entry 2 -o frame.png testimgs/gif/disposal-opaque.gif
./picsetgo -animation all -o motion.apng testimgs/gif/disposal-opaque.gif
./picsetgo -strict-pixels -o motion.webp motion.apng
./picsetgo -metadata-diff motion.apng motion.webp
```

Indices start at zero. The `-entry 2` command saves the third displayed frame,
including pixels carried over from earlier frames. The next commands export
the entire animation as APNG and lossless WebP, verify the WebP pixels
and [compare playback and metadata](docs/metadata/api.md#compare-two-files).
APNG, animated WebP and [eligible GIF animations](docs/formats/gif.md#export-palettes-and-frame-sizes)
can store small changes as partial frames.
Repeated frames keep their own durations.
For [lossless WebP](docs/formats/webp.md#writing), use `-webp-fast` to prioritize speed or
`-webp-low-memory` to reduce working memory. Both can produce larger files.

See [installation and selective builds](docs/getting-started.md) and the
[CLI guide](docs/cli.md) for more options.

### In a Go application

To use the APIs documented on this branch, run the following in your Go module.

```sh
go get github.com/rabenauge/picsetgo@main
```

For a tagged version, see the [release installation instructions](docs/getting-started.md#use-a-tagged-release-in-another-go-module).
The example below reads a file and writes a PNG to standard output.

```go
package main

import (
    "log"
    "os"

    "github.com/rabenauge/picsetgo"
    _ "github.com/rabenauge/picsetgo/formats/all"
)

func main() {
    if len(os.Args) != 2 {
        log.Fatal("supply one input image")
    }
    img, err := picsetgo.DecodeFile(os.Args[1])
    if err != nil {
        log.Fatal(err)
    }
    for _, warning := range img.Warnings {
        log.Print(warning)
    }
    if err := picsetgo.Encode(os.Stdout, img, "png", nil); err != nil {
        log.Fatal(err)
    }
}
```

Save it as `main.go` and run `go run main.go input.tiff > output.png`.
The decoded `*picsetgo.Image` implements Go's `image.Image` interface.
The [Go guide](docs/go.md) covers readers, writers, animation, data URLs
and registration with Go's `image` package.

## Work with image collections

List entries without rendering the images. Decode only the page you need,
or export the collection as a ZIP archive.

```sh
picsetgo -entry 0 -metadata-policy preserve -o stack.fits stack.xisf
picsetgo -entry 5 -o planet.png planets.ser
picsetgo -collection scan.tiff
picsetgo -entry 1 -o second.png scan.tiff
picsetgo -export-all -format png -o pages.zip scan.tiff
```

In Go, use [`OpenCollection`](docs/collections.md) and call `Info(i)`,
`Metadata(i)`, `Preview(i, opts)` or `Decode(i)` on the same collection.

## Work with metadata

Check the [metadata matrix](docs/metadata/matrix.md) for available operations.
The [runnable Go examples](examples/README.md) cover inspection, XMP exchange,
verified cleanup and a native Koala color edit.

Inspect a photograph, write a titled copy or remove GPS information.
Each command starts from the original file.

```sh
picsetgo -metadata photo.jpg
picsetgo -metadata-json layers.kra
picsetgo -entry 1 -set-title Right -o labeled.mpo stereo.mpo
picsetgo -native-metadata palette.json -o recolored.iff original.iff
picsetgo -embedded thumbnail:160x120 -o thumb.png photo.jpg
picsetgo -set-title "North Sea" -o titled.jpg photo.jpg
picsetgo -remove-gps -o public.jpg photo.jpg
picsetgo -metadata-diff-json photo.jpg public.jpg
```

Use [JSON and XMP sidecars and directory batches](docs/metadata/sidecars.md) to
back up normalized fields or prepare a folder of copies.

```sh
picsetgo -export-metadata-json -o photo.json photo.jpg
picsetgo -export-metadata-xmp -o photo.jpg.xmp photo.jpg
picsetgo -metadata-batch -recursive -metadata-glob '*.jpg' -remove-gps -o public photos
```

See [metadata operations](docs/metadata/README.md) for supported fields,
[privacy cleanup](docs/metadata/privacy.md) for removing sensitive data and
[conversion policies](docs/metadata/transfer.md) for choosing what to retain
when saving in another format.

## Contributing and license

Contributions are welcome. See the [development guide](docs/development/README.md),
[testing instructions](docs/testing.md) and [roadmap](docs/development/roadmap.md).
Run `make benchmark` to [measure loading, saving, previews and metadata](docs/testing.md#benchmarks).
Use `make benchmark-metadata` for metadata alone and `make metadata-interop`
for [ExifTool and Exiv2 checks](docs/testing.md#independent-readers).
Use `make benchmark-encode BENCH_FILTER='^(jpeg|png-16bit)'` to focus on
JPEG and 16-bit PNG export. Run `make benchmark-baseline` before a change
and `make benchmark-compare` afterwards for a Markdown report.
Use `make benchmark-check` to compare local changes with `HEAD` in alternating runs.
Run [`make benchmark-decoders`](docs/testing.md#decoder-performance)
to [compare 88 decoders with earlier builds, ImageMagick, libvips and Qt](docs/verification/2026-12-30-decoder-current.md).
Run [`make benchmark-memory`](docs/testing.md#decoder-memory) to measure [Go heap allocations by decoder](docs/verification/2026-12-30-decoder-memory.md).
On Linux, `make benchmark-peak` also measures [peak resident memory](docs/verification/2026-12-30-decoder-peak.md#peak-resident-memory).
See the [follow-up timings and allocations](docs/verification/2026-12-30-decoder-optimizations.md) for individual decoders and bounded previews.
The [DDS, JPEG 2000 and WebP measurements](docs/verification/2027-01-01-preview-performance.md)
compare 128-pixel previews with v0.6.4 and check the decoded pixels.
The [JPEG 2000 follow-up](docs/verification/2027-01-01-jpeg2000.md)
measures full 4K images and previews with one and four CPUs.
Use [`make benchmark-large` and `make benchmark-encoders`](docs/testing.md#large-images-and-encoders)
for [large photos, textures and encoder speed, size and quality](docs/verification/2026-12-30-large-images.md).

**Authors** Bodo Hinüber and Thomas Titus Grothaus

**License** [MIT](LICENSE)
