# Metadata policies during conversion

[Documentation](../README.md) · [Metadata](README.md)

Use `-metadata-policy` with an image export to choose which source fields
follow the pixels. Without this option, each encoder keeps its usual behavior.
Conversion encodes the image again, so pixel quality depends on the encoder.

```sh
picsetgo -metadata-policy preserve -o output.png input.iff
picsetgo -metadata-policy privacy -o public.webp photo.jpg
picsetgo -metadata-policy custom -metadata-fields title,authors -metadata-strict -o credits.png input.iff
```

[FITS output](../formats/fits.md#export) under `preserve` or unrestricted
`strict` can also carry telescope, observer, observation time, filter,
origin and history. These values may identify people or locations.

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
The [round-trip audit](../verification/2026-12-22-metadata-roundtrip.md)
shows which fields survived each tested conversion.

`pixelAspectRatio` is physical pixel width to height, such as `10:11`.
IFF stores those dimensions directly in [DGBL for DEEP](reading.md#rgb8-rgbn-and-deep)
or [BMHD for other bitmaps](https://wiki.amigaos.net/wiki/ILBM_IFF_Interleaved_Bitmap).
[PNG pHYs](https://www.w3.org/TR/png-3/#11pHYs)
stores horizontal and vertical densities, so the ratio is inverted on disk.
When both resolution axes round to the PNG pixels-per-meter values,
`privacy` keeps the more precise DPI on targets that support it. If the
values disagree, the PNG density takes precedence for both axes.
For PNG `pixelsPerMeter` values such as `6000:3000`, export to IFF retains
the reduced pixel ratio `1:2` and reports the loss of absolute density.
