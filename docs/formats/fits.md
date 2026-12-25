# FITS astronomical images

[Documentation](../README.md) · [Format support](README.md) · [Collections](../collections.md)

<!-- formats: fits -->

PicSetGo reads uncompressed Flexible Image Transport System files
(`.fits`, `.fit`, `.fts`) under the key `fits`. It recognizes a primary
header by its `SIMPLE` card. Both image import and metadata access are
read-only. There is no FITS encoder.

## Find an image

A header/data unit (HDU) can contain an image, a table or no data. The
default decoder opens the first nonempty primary or `IMAGE` array with
at least two axes. It skips tables and one-dimensional arrays.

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
  Floating-point data wholly within 0 to 1 uses that range. Other images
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

Metadata transfer copies supported normalized fields to the target.
FITS-specific header cards stay in the source.

## Limits

The importer skips binary tables, including tile-compressed images.
It does not decompress gzip files, interpret random groups, apply WCS
transformations or verify checksums. The scanner accepts up to 8 MiB of
headers in total. The usual PicSetGo input and raster limits also apply.

See NASA's [FITS standard](https://fits.gsfc.nasa.gov/fits_standard.html)
and the [Astropy guide to image scaling](https://docs.astropy.org/en/stable/io/fits/usage/image.html).
