# Radiance HDR

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: radiance xyze -->

| Operation | Support |
| --- | --- |
| Input | Radiance HDR RGBE and XYZE import (`.hdr`, `.pic`, `.rgbe`, `.xyze`), with native HDR samples and an SDR preview |
| Output | Radiance HDR RGBE (`.hdr`, `.pic`, `.rgbe`) and XYZE (`.xyze`) images |

## Reading and writing

```sh
picsetgo -o preview.png environment.hdr
picsetgo -o environment.exr environment.hdr
picsetgo -o environment.hdr environment.exr
picsetgo -o environment.xyze environment.hdr
picsetgo -o preview.png environment.xyze
```

The `radiance` decoder reads both RGBE and XYZE. For an XYZE file,
`picsetgo -info-json` reports `format: "radiance"` and `meta.encoding: "xyze"`.
The separate `xyze` key selects the output encoding. To check whether your
build can read XYZE, run `picsetgo -format-capabilities radiance`.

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

## Metadata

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

See the [metadata adapter reference](../metadata/adapters.md) for field support and editing restrictions.
