# SER astronomy video

[Documentation](../README.md) · [Format support](README.md) · [Collections](../collections.md)

<!-- formats: ser -->

PicSetGo reads astronomy recordings with the 178-byte `LUCAM-RECORDER`
header under the key `ser`. The default image is the first frame.
Each frame is independently selectable in the browser or a collection.

```sh
picsetgo -collection planets.ser
picsetgo -entry 5 -metadata-json planets.ser
picsetgo -entry 5 -metadata-policy preserve -o planet.fits planets.ser
picsetgo -export-all -format png -o sequence.zip planets.ser
```

In Go, import `github.com/rabenauge/picsetgo/formats/ser` and call
`ser.DecodeFrame(r, 5)`. Indices start at zero. With a seekable
`io.ReaderAt` such as an open file, this reads the header, selected
frame and optional timestamps without buffering the rest of the video.
The shared registry and collection APIs use the usual 512 MiB input
limit. The decoder accepts up to 65,535 frames.

## Pixels

| Color ID | Storage | Display |
| --- | --- | --- |
| 0 | Mono | Grayscale |
| 8–11 | RGGB, GRBG, GBRG, BGGR | Raw mosaic in grayscale |
| 16–19 | CYYM, YCMY, YMCY, MYYC | Raw mosaic in grayscale |
| 100, 101 | Interleaved RGB or BGR | RGB |

The top-left pixel comes first. Samples with 1–8 significant bits use
the high bits of a byte. Samples with 9–16 bits use the low bits of a
16-bit word. The display scales this range to 16 bits. For raw data,
use `img.Image.(*ser.Image).Pix`. The source order is unchanged.

PicSetGo follows the [Siril convention](https://siril.readthedocs.io/en/latest/file-formats/SER.html)
for 16-bit samples. Flag 0 means little-endian and 1 means big-endian.
Recorders following the opposite interpretation in the
[SER v3 document](https://grischa-hahn.hier-im-netz.de/astro/ser/SER%20Doc%20V3b.pdf)
can produce swapped values. There is no demosaicing, stacking, automatic
playback or SER encoder.

## Metadata

`Metadata.SER` in Go and `ser` in JSON report the camera and color IDs,
layout, byte order, depth, observer, instrument, telescope, frame count
and selected frame number. Observer and instrument map to `authors` and
`cameraModel`. The metadata adapter retains the header and optional
timestamp trailer in `Native`.

`startLocal` and `startUTC` describe the recording. `timestampUTC` is the
selected frame's trailer timestamp when available. The exact time to
the next frame is `Ticks / TimeBase` seconds with 10,000,000 ticks per
second. Missing, nonincreasing or excessively large intervals and the
last frame have zero duration. PicSetGo does not invent a frame rate.
