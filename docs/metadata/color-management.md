# Color, HDR and print settings

[Documentation](../README.md) · [Metadata](README.md)

## Color management and ICC profiles

`Metadata.Color` reports the embedded profile, its description, color space and
rendering intent when available. It also exposes declared gamma, transfer
function, primaries, CIE xy coordinates and CICP codes. For example, JPEG
APP2 segments form one profile and PNG iCCP data is decompressed on read.
In Go, inspect `ICCProfile`, `ICCProfileName` and `ICCColorSpace`.
The optional `RenderingIntent` uses ICC numbering, with 0 for perceptual,
1 for relative colorimetric, 2 for saturation and 3 for absolute colorimetric.
`ColorPrimaries` names a color system. `Chromaticities` and `WhitePoint`
report CIE 1931 xy coordinates. `CICP` retains numeric primaries, transfer
and matrix codes, including unknown values, and the full-range flag.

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

## HDR metadata

`Metadata.HDR` and the CLI's `hdr` section describe the source without
decoding pixels. `sampleType` distinguishes integer, half float, float,
shared exponent and mixed samples. `isHDR` is omitted when unknown.
PQ and HLG signal HDR. The inspector also recognizes HDR formats such as
Radiance RGBE/XYZE, floating-point OpenEXR and JPEG XR, 32-bit PSD and
BC6H textures. Integer precision alone does not determine dynamic range.

[Ultra HDR JPEG](../formats/jpeg.md#ultra-hdr) reports `hdr.isHDR` and
`hdr.gainMap`. The gain limits and display capacities are in stops (log₂).
Scalar gain, gamma and offset values are repeated in RGB order. The channel
count describes the auxiliary JPEG itself.

[PNG](https://www.w3.org/TR/png-3/) and the primary image in AVIF, HEIC
and HEIF can provide `maxCLL`, `maxFALL` and `masteringDisplay`. Luminance
uses cd/m². A zero content light level is unknown. The mastering display
has its own RGB primaries and white point, separate from `color`.

PFM and PHM store the positive sample multiplier in `hdr.scaleFactor` and
the byte order in `technical.byteOrder`.
Radiance `exposure` and `colorCorrection` accumulate repeated factors.
OpenEXR can supply `whiteLuminance`. `toneMapping` names a reported method.
For `decoded.FromImage` this can describe the decoder's preview. Nondefault
JPEG XL rendering guidance appears separately in `toneMappingParameters`.
These read-only fields are excluded from text edits and transfers.

## Print resolution, pixel shape and gamma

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
