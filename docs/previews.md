# Identification and bounded previews

[PicSetGo](../README.md) · [Documentation](README.md)

Import `github.com/rabenauge/picsetgo/formats/all` for its registration side
effects, or link just the formats your application accepts.

- `MatchSignature(header)` returns a format name and a boolean from at most
  128 bytes. It ignores length-only matches and does not validate the file.
  A negative result leaves room for formats that need a directory or a complete
  header. A short TIFF prefix can also belong to a RAW container. A JPEG
  signature can belong to an [MPO file](formats/mpo.md). Use `Identify`
  with the complete file to check for indexed views.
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

- [JPEG](formats/jpeg.md) can reconstruct 4:2:0 images at half, quarter or
  eighth resolution in pure Go. This can change fine details. Ultra HDR
  and unsupported scan layouts use the full decoder.
- [PNG](formats/png.md) can filter and scale RGB8 and RGBA8 scanlines.
  [Lossless WebP](formats/webp.md) can stream rows from a bounded history
  window. Both use the usual preview interpolation and preserve alpha.
  The source limits still apply to all three optimizations.
- [DDS](formats/textures/dds.md#previews) can sample compressed blocks
  directly for small previews. It always uses the base level.
- [JPEG 2000](formats/jpeg2000.md) can reconstruct a smaller resolution
  before scaling. Preview pixels can differ from a resized full decode.
  The original dimensions must pass the source raster limits. The component
  workspace check uses the resolution being reconstructed, including
  any retry at full size.
- Camera RAW selects a stored preview before decoding. With `FullSize`, it
  requests the largest available preview.
- PSD and PSB can return an embedded thumbnail if the saved composite exceeds
  the budget, even with `FullSize`. Check `Image.Warnings` for this fallback.
- Animated WebP previews render only the first displayed frame. APNG previews use the default PNG image.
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

## EXIF display orientation

Set `PreviewOptions.AutoOrient` to apply all eight EXIF orientations,
including mirrored images, for JPEG, MPO, TIFF, PNG and WebP in `DecodePreview` and `DecodePreviewBytes`.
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
the original bytes are unchanged. TIFF uses the first directory, PNG uses
`eXIf` and WebP uses `EXIF`. Embedded RAW images retain the
[camera preview orientation rules](formats/camera-raw.md#reading-embedded-previews).

To export displayed pixels, call `img.AutoOrient(data)` on the stored image
returned by `picsetgo.Decode(data)`, then pass the result to the encoder.
This view shares the original pixels and preserves sample precision. Do not
copy the original orientation tag onto the output. For individual TIFF pages and MPO views,
`collection.Preview(i, picsetgo.PreviewOptions{FullSize: true, AutoOrient: true})`
uses the selected entry's orientation. The CLI accepts `-auto-orient` for single
exports, including `-entry`. ZIP export keeps the stored orientation.

## Optional native JPEG and PNG reduction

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

## External palettes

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
