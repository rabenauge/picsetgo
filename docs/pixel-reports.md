# Check for pixel loss during conversion

[Documentation](README.md) · [Saving images](saving.md) · [Metadata transfer](metadata/transfer.md)

PicSetGo can reopen an export and compare it with the decoded image you
gave the encoder. This checks the actual output, including the selected
quality, palette and animation settings. It costs an extra decode and a
pass over the pixels, so it is off by default.

## Command line

```sh
picsetgo -pixel-report -o photo.jpg source.png
picsetgo -pixel-report-json -o copy.png source.tiff > report.json
picsetgo -strict-pixels -o copy.png source.tiff
```

`-pixel-report` writes a summary to stderr. `-pixel-report-json` reserves
stdout for one JSON object and cannot be combined with a Sixel preview.
Both modes allow the export to proceed. `-strict-pixels` requires a verified
match before writing. On a mismatch or failed verification, it prints the
report, exits with code 1 and leaves any existing destination intact.
Combine it with `-pixel-report-json` for automation.

| Status | Meaning |
| --- | --- |
| `identical` | All compared frame geometry and samples match, including alpha. |
| `changed` | At least one sample, frame count, canvas size or frame rectangle differs. |
| `unverified` | The output could not be decoded as expected or a full sample comparison was unavailable. Check `reason`. |

For example, converting a four-frame GIF to PNG can yield
`changedPixels: 0` for the first frame and still have status `changed`.
Check `source.frames` and `output.frames` before interpreting the count.
Use `-entry` to check a single collection entry. The check applies to single
exports, including animated files. ZIP export and metadata-only edits are
outside its scope.

## Go

Import the destination decoder, for example with
`import _ "github.com/rabenauge/picsetgo/formats/all"`. Compare the final
bytes returned by `picsetgo.EncodeBytes` or `decoded.EncodeBytes` before
saving them.

```go
func checkedPNG(ctx context.Context, img *picsetgo.Image) ([]byte, error) {
    data, err := picsetgo.EncodeBytes(img, "png", nil)
    if err != nil {
        return nil, err
    }
    report, err := picsetgo.CompareEncodedPixels(ctx, img, "png", data,
        picsetgo.DecodeLimits{MaxDecodedBytes: 128 << 20})
    if err != nil {
        return nil, err
    }
    if report.Status != picsetgo.PixelsIdentical {
        return nil, fmt.Errorf("pixel check failed: %s", report)
    }
    return data, nil
}
```

Use `picsetgo.ComparePixels(ctx, original, reopened)` if both images are
already decoded. Both functions return a [PixelReport](../pixel_report.go).
Cancellation and invalid input images return errors. Readback failures,
including missing decoders and exceeded budgets, yield `unverified`.
The comparison does not allocate a difference image.

## Browser and WebAssembly

In **Pixel comparison**, choose **Report changes** or **Require identical
pixels** before **Review export**. A failed strict check keeps the source
open so you can change the output format and retry.

```js
const result = picsetgoConvert(bytes, "jpeg", {
    policy: "none", pixelReport: true, strictPixels: true
});
if (result.pixelReport) console.log(result.pixelReport.summary);
if (result.error) throw new Error(result.error);
```

The same options work with `picsetgoExport` and the worker's `transfer`
object. The report is returned as `pixelReport` alongside the metadata
transfer plan. Strict rejection returns the report and an error without
download bytes. The browser allows 64 MiB of encoded input and a 128 MiB
decoded budget for the additional read.

## What the numbers mean

- `comparedPixels` counts positions across matching frame pairs.
  `changedPixels` counts each differing position once. `colorChanges`,
  `alphaChanges` and `floatChanges` can overlap. `firstChangedFrame`
  is the zero-based index of the first differing pair.
- The comparison uses straight RGBA with 16-bit channels. An 8-bit value
  expands by multiplication by 257. `maxRGBDelta` and `maxAlphaDelta`
  range from 0 to 65535. `hiddenRGBChanges` includes RGB differences where
  both alpha values are zero, when the decoded colors retain that data.
- `lostTransparency` counts pixels that became opaque. `lostPartialAlpha`
  counts partially transparent pixels that became fully transparent or opaque.
- `sampleBits` and `paletteSize` describe the decoded primary raster.
  A palette or lower sample depth can still represent all input values
  exactly. Palette order, container bit packing and file bytes are irrelevant.
- When both sides expose `PremultipliedRGBAFloat32At`, the comparison
  also checks the bits of the four linear samples. With only one such
  raster, display differences are reported, but matching display colors
  alone cannot verify the linear samples.
- Frames are paired by index. For GIF to APNG or animated WebP,
  `CompareEncodedPixels` composites the source frames before comparing
  displayed canvases. For full-frame animations exported to GIF, it
  composites the output so unchanged areas outside a stored rectangle
  are checked too. `ComparePixels` compares the supplied rasters directly. `geometryChanges`
  counts pairs skipped because dimensions or animation offsets differ.
  Still images use coordinates relative to their top left. For icons,
  the decoder's primary resolution may differ from the input size.

The baseline is the raster after decoding, entry selection and any requested
orientation. Use an [import report](import-reports.md) to check for earlier
reductions in precision or missing frames. The export comparison excludes
other layers, unselected resolutions, playback timing, color management
and native channels outside the exposed samples. Use the separate
[metadata policy](metadata/transfer.md) to check tags, profiles and playback.
