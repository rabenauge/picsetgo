# Loading and saving images in Go

[PicSetGo](../README.md) · [Documentation](README.md)

Start with the [installation guide](getting-started.md). Use `formats/all` for the full registry or import the individual format packages your program needs.

Use an [import report](import-reports.md#go) to compare the decoded raster with the original file headers.

## Decode a file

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

[JPEG-LS](formats/jpegls.md) exposes the coding precision and NEAR in
`img.Meta["jpegls"].(jpegls.Header)`. [Scitex CT](formats/scitex.md)
keeps four-channel data as `*image.CMYK` and exposes the separation mask
in `img.Meta["sct"].(sct.Header)`. Use the PicSetGo registry or the
format packages directly for these two formats.

For [Pixar Raster](formats/pxr.md), `img.Meta["pxr"].(pxr.Header)` describes
the source tiles. On 12-bit images, use `img.Image.(*pxr.Image12).Pix`
to access the original fixed-point codes.

## Select an image from a container

Use [image collections](collections.md) to inspect and decode individual
entries. The meaning of an entry depends on the container.

| Input | Selection |
| --- | --- |
| [MPO](formats/mpo.md) | Each JPEG view is a `page`. Call `c.DecodeOriented(i)` for that view's display orientation and `c.Metadata(i)` for its MPF record. |
| [Ultra HDR JPEG](formats/jpeg.md#ultra-hdr) | The base photograph and gain map use the `jpeg` key. Look for `picsetgo.EntryGainMap` in `c.Entries()` to extract the map. |
| [SER](formats/ser.md) | Call `ser.DecodeFrame(r, i)` to read one frame from a seekable recording. |
| [XISF](formats/xisf.md) | Call `xisf.DecodeImage(r, i)` to access the selected image and its original samples. |
| [FITS](formats/fits.md) | Use `fits.DecodeHDU(r, hdu, plane)` or match `SourceIndex` and `Layer`. Read physical samples with `img.Image.(*fits.Image).PhysicalAt(x, y, channel)`. |
| [Vita GXT](formats/textures/gxt.md) | Select a texture and mip with `gxt.DecodeTexture(r, index, level)`. The decoder loads the selected P4 or P8 palette automatically. |
| [PS4 GNF](formats/textures/gnf.md) | Select a texture, cube face and mip level with `gnf.DecodeFace(r, index, face, level)` or match `SourceIndex`, `Layer` and `Level`. |
| [GTX, BFLIM, XTX and TXTR](formats/textures/nintendo.md) | Use `gtx.DecodeTexture(r, index, level)`, `xtx.DecodeTexture(r, index, level)`, `txtr.DecodeMipmap(r, level)` or `bflim.Decode(r)`. |
| [3DS BCLIM and CTPK](formats/textures/3ds.md) | Use `bclim.Decode(r)` for a layout image and `ctpk.DecodeTexture(r, index, level)` for one package entry. |
| [Switch BNTX](formats/textures/bntx.md) | Match `SourceIndex`, `Layer` and `Level`, then pass the entry's `Index` to `c.Decode`. Use `bntx.DecodeLayer` for direct access to one surface on a seekable input. |

## Shared export API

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

For [FITS export](formats/fits.md#export), use `&fits.EncodeOptions{Bitpix: -64}`
as `FormatOptions` for 64-bit floats. The default retains FITS and XISF precision.

For [TGA](formats/tga.md#export), pass `&tga.EncodeOptions{RLE: true}` as
`FormatOptions` to compress scanlines. [DDS](formats/textures/dds.md#export)
and [PS4 GNF](formats/textures/gnf.md#export) accept `*dds.EncodeOptions`
and `*gnf.EncodeOptions` respectively for BC compression, additional mip
levels and the sRGB flag. Use `Compression: "bc7"` for RGBA or `"bc6h"` for HDR RGB.

To write a single [BNTX texture](formats/textures/bntx.md#export-a-texture),
use the `bntx` key with optional `*bntx.EncodeOptions` for the texture name,
sRGB declaration and additional mip levels.

Use [`CompareEncodedPixels`](pixel-reports.md#go) to check a buffered export before saving.

PNG, APNG and GIF are registered automatically, even without importing any decoder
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
`png.BestCompression`. GIF currently accepts only nil.
[Palette selection and frame cropping](formats/gif.md#export-palettes-and-frame-sizes)
are automatic. Unsupported options fail
with `ErrInvalidEncodeOptions`, rather than silently being ignored.

### Convert an animation

```go
// Register the input decoders and WebP encoder with formats/all.
img, err := picsetgo.DecodeAnimation(data, picsetgo.DecodeLimits{MaxDecodedBytes: 128 << 20})
if err != nil {
    return err
}
return picsetgo.Encode(writer, img, "apng", &picsetgo.EncodeOptions{
    Animation: picsetgo.AnimationAllFrames,
})
```

Use `"webp"` for lossless 8-bit output. Pass
`&webp.EncodeOptions{LowMemory: true}` as `FormatOptions` to reduce encoder
memory use or `&webp.EncodeOptions{Fast: true}` for faster lossless export.
Both can increase file size. Select only one and leave quality at zero.
See [WebP options](formats/webp.md)
for lossy color. `DecodeAnimation` skips a separate APNG poster. Ordinary
`Decode` returns the default PNG image and all frames of animated WebP.
Both animation encoders can store partial frames automatically.
`DecodeAnimation` returns full displayed canvases for APNG and WebP.
For GIF, it retains raw frame rectangles. Use `Playback.ForEach` to
composite them before inspecting displayed pixels.
For large files, [open a collection](collections.md) to read individual frames.

For a custom animation, set `Image.Image` to the first image and populate
`Image.Frames` with equally sized canvases. `AnimationFrame.Delay` uses
centiseconds. For APNG and animated WebP, optional `Meta["frameTiming"]`
(`[]picsetgo.FrameTiming`, one per frame) takes precedence. Each duration
is `Ticks / TimeBase` seconds. GIF export uses `AnimationFrame.Delay`.
`Meta["plays"]` is a `uint32` counting complete plays, with zero for infinite
playback. GIF uses its native repeat count. `img.Playback()` and
`Playback.ForEach` expose displayed frames in order. Copy a canvas before
retaining it past the callback.

### Discover encoders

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

## Go `image` compatibility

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
`DecodeReader`, `DecodeFile` and PicSetGo's format-specific `Decode(io.Reader)`
functions accept up to 512 MiB of encoded input. A forward-only stream may be
read one byte past the limit to detect overflow and return
`picsetgo.ErrInputTooLarge`.

[BigTIFF](formats/tiff.md) shares the `tiff` registry key. Check
`img.Meta["variant"] == "BigTIFF"` after decoding. Use `OpenCollection`
and call `Metadata(i)` and `Decode(i)` for the same zero-based page.
The default decoder reads the first page.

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

`formats/stdimage` also enables all bundled decoders in PicSetGo's own
registry. Its additional standard registrations are ANI, ASTC, Basis Universal, BigTIFF, BLP, BMP, CTPK, DCX, DDS, Farbfeld, FITS, GIM, GTX, GVR, GXT, ICNS,
JPEG XL, JPEG XR, KTX1, KTX2, QOI, NetPBM (P1–P7, PFM and PHM), OpenEXR, Pixar Raster, PKM, PVR,
Radiance HDR, SER, SGI RGB, Softimage PIC, Sun Raster, TEX0, PlayStation TIM/TIM2, TPL, VTF, XISF, XTX, XVR and
IFF ILBM/PBM/ACBM/RGB8/RGBN/DEEP/ANIM. The existing
`formats/all` import does not add these standard registrations. The PSD/PSB package registers its own standard Go decoder. JPEG, PNG, GIF, classic TIFF and
WebP keep their Go decoders and their PicSetGo adapters; the bridge does not
register competing implementations for them. As with any Go image codec,
an already registered matching decoder takes precedence.

For the additional PicSetGo codecs, `image.Decode` returns `*picsetgo.Image`
through the `image.Image` interface. Its image methods expose the same primary
image as the existing API; callers can type-assert the wrapper to inspect
`Frames`, `Meta` or `Warnings`. For GIF, classic TIFF and WebP, use
`picsetgo.DecodeReader` when those PicSetGo fields or compatibility handling are
needed. The standard format name for NetPBM is `netpbm`; the wrapper's `Format`
identifies the decoded variant as `pbm`, `pgm`, `ppm`, `pam`, `pfm` or `phm`.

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
ICO's selection of a usable image also remain available through PicSetGo or
explicit reader decoders. No catch-all standard decoder is installed.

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

## Metadata backups

Use `metadata.ExportJSON` to save normalized fields and `metadata.ImportJSON`
to create a patch for `registry.RewriteFile`. For multiple files, reuse
the registry in a `metadata.WalkFiles` callback. See the
[Go examples](metadata/api.md#json-sidecars-and-directory-walks).

## Related APIs

- [Image collections](collections.md) for pages, frames and other entries
- [Identification and previews](previews.md) for bounded loading
- [Metadata API](metadata/api.md) for source inspection and edits
- [Format registry](capabilities.md) for discovering available codecs
- [Native export APIs](exports.md) for hardware-specific data and sample formats
