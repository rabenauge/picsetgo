# Use the browser converter

[PicSetGo](../README.md) · [Documentation](README.md)

[Open the browser converter on GitHub Pages](https://rabenauge.github.io/picsetgo/).
See the [WebAssembly guide](wasm.md) for complete HTML examples, the
worker protocol, the JavaScript API and builds with selected formats.

The [import report](import-reports.md) below the preview highlights limitations such as missing frames or reduced precision.
Choose [Pixel comparison](pixel-reports.md#browser-and-webassembly) to check the exported pixels before downloading.

Copy `picsetgo-converter.js`, `picsetgo-converter.css`, `picsetgo-worker.js`,
`wasm_exec.js` and `picsetgo.wasm` from [the static example](wasm-example)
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

Choose a [metadata policy](wasm.md#metadata-transfer) and click
**Review export**. **Preserve** is the browser component's default. It
includes compatible ICC profiles and can carry GPS coordinates and camera
serial numbers. Choose **Privacy** for a smaller selection or **Choose
fields** to select individual tags. Compare the original with the encoded
file, check warnings and click **Download**. Changing the settings clears
the previous download.

For [TIFF and BigTIFF](formats/tiff.md), choose a page under **Image entry**
to preview its pixels and inspect its metadata. **Apply EXIF orientation**
uses that page’s orientation. Saving as TIFF produces a single classic TIFF image.

For [MPO](formats/mpo.md), choose a JPEG view under **Image entry**.
**Apply EXIF orientation** uses the selected view's orientation.
For [Ultra HDR JPEG](formats/jpeg.md#ultra-hdr), choose the `gainMap` entry
to inspect or save the auxiliary image separately.

[JPEG-LS](formats/jpegls.md) previews show the source precision and
whether the image is lossless. For [Scitex CT](formats/scitex.md), the
summary reports the source color model. CMYK previews use RGB conversion.

For [Pixar Raster](formats/pxr.md), the summary shows the sample depth and
compression. The metadata table includes the header and its inline label.
The preview maps 12-bit fixed-point samples to the display range.

For [FITS](formats/fits.md), use **Image entry** to choose an image or
cube plane. The summary shows its native HDU number and BITPIX value.
The metadata table includes observation headers. Gzip and tiled FITS
are supported on input. Choose **FITS sample type** for uncompressed
output. Auto keeps native FITS and XISF samples. PNG uses the preview.

For [XISF](formats/xisf.md), the entry selector lists the images and
the summary reports sample type and color space. For [SER](formats/ser.md),
choose a frame to inspect its layout and available UTC timestamp. Save a
single frame or use ZIP export for the sequence.

For [TGA](formats/tga.md#export), choose **None** or **RLE** under
**TGA compression**. For [DDS](formats/textures/dds.md#export) or
[PS4 GNF](formats/textures/gnf.md#export), choose a mip level under
**Image entry**. GNF also offers textures and faces. Set **DDS compression**
or **GNF compression** to **None (RGBA8)** or a BC format, then choose
**Additional mip levels**.
BC7 supports alpha. BC4 and BC5 keep one or two data channels. BC6H stores
HDR RGB without alpha.

For [PlayStation Vita GXT](formats/textures/gxt.md), **Image entry**
lists the textures and mip levels. The preview and PNG export use the
embedded palette selected by each indexed texture.

Open a [Wii U GTX or BFLIM, Switch XTX or GameCube/Wii TXTR](formats/textures/nintendo.md)
file to preview it. **Image entry** lists textures and mip levels for
GTX and XTX and the mip levels of a TXTR image.

Open a [Nintendo 3DS BCLIM or CTPK](formats/textures/3ds.md) file to
preview it. For CTPK, use **Image entry** to choose a texture and mip
level. Save the selected image as PNG to retain its alpha channel.

For [Nintendo Switch BNTX](formats/textures/bntx.md), **Image entry** lists
textures by name, layer and mip level. Choose **BNTX** under **Save as** to
write one RGBA8 texture. **Additional mip levels** generates smaller images
from the selected raster. Set it to zero to export just that raster.

For a multipage [DCX document](formats/dcx.md), **Default view** opens
the first page. Choose another page under **Image entry**. The preview
shows the page number, dimensions, color mode and available DPI. Expand
**Source metadata** for the PCX header fields. **Save as** exports the
selected page. **Save all as PNGs in ZIP** exports every page without
optional metadata. To edit the original document's resolution, use the
[WebAssembly API](wasm.md#edit-a-dcx-page) or [CLI](formats/dcx.md).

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

Use **Compare original file metadata with another image** in the default
view to compare two files without converting them. The table shows both
sets of values and may reveal personal data. The original stays open.

For [JSON sidecars](metadata/sidecars.md), use the [JavaScript API](wasm.md#metadata)
or [worker messages](wasm.md#message-reference) in your own page. The
converter component has no sidecar controls.

The initial output is APNG for APNG and animated WebP, GIF for other
multi-frame animations and PNG for still images. Select **APNG** or **WEBP**
to keep animation playback. Select a single frame for still export. Choose
WebP compression and quality (including fast and low-memory lossless searches), JPEG quality, PNG compression, KTX2 texture compression or PlayStation TIM color depth under **Save as**. The
format menu lists the registered encoders, including JP2 and J2K. Native
retro formats have the same palette and dimension requirements as the CLI.
The browser also opens PSD and PSB composites, including HDR documents.
Select a texture and its companion palette together when importing indexed TEX0,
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
