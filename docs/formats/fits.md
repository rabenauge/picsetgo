# FITS astronomical images

[Documentation](../README.md) · [Format support](README.md) · [Collections](../collections.md)

<!-- formats: fits -->

PicSetGo reads and writes Flexible Image Transport System images
(`.fits`, `.fit`, `.fts`) under the key `fits`. It also reads gzip-wrapped
files and tiled FITS images. Output is one uncompressed primary HDU.

## Find an image

A header/data unit (HDU) can contain an image, a table or no data. The
default decoder opens the first nonempty primary or `IMAGE` array with
at least two axes, including supported tiled images in binary tables.
It skips ordinary tables and one-dimensional arrays.

```sh
picsetgo -collection sky.fits
picsetgo -entry 0 -metadata-json sky.fits
picsetgo -entry 0 -metadata-policy preserve -o sky.png sky.fits
```

Each [collection](../collections.md) entry is a `part`. Its `SourceIndex`
counts all HDUs from zero, including skipped units. Its `Layer` identifies
the plane within that HDU. For example, an empty primary HDU followed by
a table and an image puts the first image at **entry 0** and **HDU 2**.
The entry name uses `EXTNAME` when available.

PicSetGo treats a three-dimensional array with exactly three planes as
planar RGB when `CTYPE3` is absent, empty, `RGB`, `COLOR` or `COLOUR`.
This is a display convention. A spectral or time axis such as `FREQ` or
`TIME` yields separate grayscale planes. Other cubes and higher-dimensional
arrays use grayscale planes with axis 3 varying fastest.

## Access original samples in Go

Import `github.com/rabenauge/picsetgo/formats/fits`. Pass a native HDU
number to `DecodeHDU`, or use `-1` for the first image. Both coordinates
and channels start at zero.

```go
img, err := fits.DecodeHDU(r, -1, 0)
if err != nil {
    return err
}
samples := img.Image.(*fits.Image)
value, valid := samples.PhysicalAt(0, 0, 0)
header := img.Meta["fits"].(fits.Header)
fmt.Println(header.HDU, header.Keywords["OBJECT"], value, valid)
```

- `Pix` contains the original bytes of the selected image or plane in FITS
  order, big-endian with consecutive color planes. `BITPIX` supports unsigned
  8-bit, signed 16-, 32- and 64-bit integers and 32- or 64-bit floating
  point (`-32`, `-64`).
- `PhysicalAt` and `At` use a top-left origin. The first stored row appears
  at the bottom. `PhysicalAt` computes `stored × BSCALE + BZERO` in
  `float64`. For exact 64-bit integers, use `Pix`. Integer `BLANK`, NaN
  and infinite values return `valid == false` and appear black.
- `At` exposes a 16-bit grayscale or RGB preview. Unscaled bytes and
  signed 16-bit samples use their full range. The unsigned 16-bit
  convention (`BSCALE=1`, `BZERO=32768`) preserves values from 0 to 65535.
  The corresponding 32- and 64-bit unsigned offsets also use their
  full ranges. Floating-point data wholly within 0 to 1 uses that range. Other images
  use a linear stretch across the finite physical values of the selected
  image, shared by all channels. For constant data the range includes
  zero. `img.Meta` reports `displayMin`, `displayMax`, `plane` and `planeCount`.
  Conversions such as PNG use this preview. Keep the FITS source for
  scientific analysis.

## Metadata

The [metadata reader](../metadata/reading.md) reads through the selected
header without decoding its pixels. Go exposes `Metadata.FITS`. CLI JSON
and WebAssembly expose `fits`, including `hdu`, `axes`, `bitpix`, `channels`,
`bscale`, `bzero` and optional `blank`.

`keywords` maps each keyword to a list of strings in occurrence order.
Look here for `DATE-OBS`, `TELESCOP`, `OBSERVER`, `FILTER`, `BUNIT`, WCS
coordinates and repeated `HISTORY` cards. An extension keeps the primary
header separate in `primaryKeywords`. The adapter also returns the original
padded header blocks in Go's `Native`, including card comments and spacing.

| Selected HDU keyword | Normalized field |
| --- | --- |
| `OBJECT` | `title` |
| `AUTHOR` | `authors` |
| `COMMENT` | `comments` |
| `INSTRUME` | `cameraModel` |
| `EXPTIME` | `exposureTime` in seconds |

Use `-set-title`, `-set-author` or the metadata API to change fields in
an uncompressed image header. The adapter can set or remove all five
fields and append authors or comments. Each value must fit one printable
ASCII card. Strings have 68 bytes after escaping apostrophes, comments
have 72. Avoid leading or trailing whitespace. Other cards, adjacent HDUs
and encoded samples stay intact. Checksummed, tiled and gzip-wrapped
inputs are read-only. There is no privacy cleanup of arbitrary FITS cards.

## Compressed input

```sh
picsetgo -metadata-json sky.fits.gz
picsetgo -collection mosaic.fits.fz
picsetgo -entry 0 -metadata-policy preserve -o image.fits mosaic.fits.fz
```

- Gzip input (`.fits.gz`, `.fit.gz`, `.fts.gz`) must contain a FITS
  signature. The full decoder checks the gzip stream and buffers the
  expanded file within the input limit. Header reads stop earlier.
- Tiled input (`.fz`, `.fits.fz`) uses the FITS `ZIMAGE` convention.
  PicSetGo reads Rice (`RICE_1`, 8-, 16- and 32-bit integers), `GZIP_1`
  and byte-shuffled `GZIP_2`. It supports fallback gzip tiles and
  quantized floating-point tiles with no dithering or either subtractive
  dither mode. Quantization in the source can already have discarded
  precision. The `fits` object shows logical image axes and sample type,
  the compression name and the original table keywords.

## Export

```sh
picsetgo -o image.fits image.png
picsetgo -fits-bitpix -64 -metadata-policy preserve -o science.fit stack.xisf
picsetgo -entry 1 -fits-bitpix 16 -o frame.fts recording.ser
```

Choose `-fits-bitpix`, the browser's **FITS sample type** or the Go
option `Bitpix`. Supported values are 8, 16, 32, 64 for integers and
-32 or -64 for floating point. The default 0 keeps the native FITS or
XISF type and otherwise selects unsigned 16-bit samples.

```go
opts := &picsetgo.EncodeOptions{FormatOptions: &fits.EncodeOptions{
    Bitpix: -32,
    Keywords: map[string][]string{"OBJECT": {"M 42"}, "FILTER": {"H-alpha"}},
}}
err := picsetgo.Encode(w, img, "fits", opts)
```

At matching precision FITS export copies native samples, scaling and
`BLANK`. XISF samples retain their bits with the appropriate byte order
and unsigned integer offset. When changing to floating point, FITS and
XISF supply physical values. Ordinary images supply normalized channels
from 0 to 1. Integer conversion uses the display raster scaled to the
unsigned output range, using `BZERO` above 8 bits. RGB uses three planes.
FITS export omits alpha, other collection entries and additional cube planes.

`-metadata-policy preserve` transfers compatible normalized fields and
the observation text cards `TELESCOP`, `OBSERVER`, `DATE-OBS`, `FILTER`,
`ORIGIN` and `HISTORY` when available. Full strict transfer uses the same
selection. The selected FITS header takes precedence over the primary
header. SER contributes its telescope, observer and selected UTC timestamp.
These extra cards are excluded from privacy and custom policies.
Go's `Keywords` also accepts `OBJECT`, `AUTHOR`, `COMMENT`, `INSTRUME` and
`BUNIT`. Keep the original file for full WCS and calibration information.

## Limits

HCOMPRESS, PLIO, tiles spanning axes above the third, random groups,
WCS transformations and FITS checksum verification are unsupported.
The scanner accepts up to 8 MiB of headers in total. The usual PicSetGo
input and raster limits also apply.

See NASA's [FITS standard](https://fits.gsfc.nasa.gov/standard40/fits_standard40aa.pdf)
and the [Astropy guide to image scaling](https://docs.astropy.org/en/stable/io/fits/usage/image.html).
