# JPEG-LS

[Documentation](../README.md) · [Format support](README.md) · [Reading metadata](../metadata/reading.md)

<!-- formats: jpegls -->

PicSetGo imports standalone JPEG-LS streams (`.jls`, `.jpegls`) under the
key `jpegls`. The decoder checks for SOF55 and skips preceding APP and
comment segments. The short `MatchSignature` probe can return `jpeg`
if SOF55 lies beyond 128 bytes. Use `Identify` with the full header or
`Decode` with the file for reliable detection.

```sh
picsetgo -info scan.jls
picsetgo -metadata-json scan.jls
picsetgo -o scan.png scan.jls
```

## Decoding

The pure Go decoder reads lossless and near-lossless images at 2–16 bits
per channel. NEAR specifies the maximum sample error in source units.
Grayscale uses one component. RGB supports separate scans, line interleave
and sample interleave. All channels must have the same size and NEAR.
Preset coding parameters (LSE type 1) are supported before the first scan.

Import `github.com/rabenauge/picsetgo/formats/jpegls` or `formats/all`.
Use `jpegls.DecodeConfig(r)` to read through the first scan header.
`jpegls.Decode(r)` returns a PicSetGo image with a Gray or NRGBA raster,
or Gray16 or NRGBA64 above 8 bits. Samples are scaled from 0–MAXVAL to the
full output range. The original precision, MAXVAL, NEAR and interleave
mode are available in `img.Meta["jpegls"].(jpegls.Header)`.

The read-only metadata adapter exposes up to 1024 COM strings preceding
the first scan as `comments`, plus dimensions, channels, precision,
compression and lossless status. Header segments are limited to 16 MiB
in total and 65,536 markers including fill bytes. APP metadata, color transforms, mapping tables, subsampling,
restart intervals, DICOM encapsulation and JPEG-LS export are unsupported.
