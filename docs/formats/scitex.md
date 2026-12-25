# Scitex CT

[Documentation](../README.md) · [Format support](README.md) · [Reading metadata](../metadata/reading.md)

<!-- formats: sct -->

PicSetGo imports Scitex continuous-tone HandShake files (`.sct`, `.ct`)
under the key `sct`. The image name occupies the first 80 bytes, followed
by the `CT` identifier. The parameter block holds the separation count,
mask and decimal row and column counts.

```sh
picsetgo -info proof.sct
picsetgo -metadata-json proof.sct
picsetgo -o preview.png proof.sct
```

## Decoding

Import `github.com/rabenauge/picsetgo/formats/sct` or `formats/all`.
`sct.DecodeConfig(r)` reads the 2048-byte header. `sct.Decode(r)` reads
8-bit samples in separate channel rows, skipping one padding byte per
channel on odd-width images. The Go raster is Gray for one channel,
opaque NRGBA for three or CMYK for four. The decoder reverses Scitex ink
polarity to preserve CMYK coverage values. PNG and browser previews
convert CMYK to RGB without a press profile.

`img.Meta["sct"].(sct.Header)` contains the name, dimensions, channel count,
separation mask and units byte. The read-only metadata adapter maps the
name to `title`, reports the color model and keeps the complete header
as a native block. Other HandShake types, spot-color separations and
Scitex export are unsupported.
