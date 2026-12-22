# WebP

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: webp -->

| Operation | Support |
| --- | --- |
| Input | WebP decoder for static images (`.webp`), by [`golang.org/x/image/webp`](https://pkg.go.dev/golang.org/x/image/webp) |
| Output | WebP (`.webp`) lossless or lossy still images with transparency |
| Image collections | For animated WebP, select a frame to decode its displayed canvas. The standard image decoder supports still WebP. See [entry selection](../collections.md). |

## Writing

WebP preserves 8-bit RGBA samples by default (VP8L). For photos, set
`-webp-quality` from 1 to 100 to use lossy color compression (VP8).
Both modes preserve the alpha channel.

```sh
picsetgo -o sprite.webp sprite.png
picsetgo -webp-quality 85 -o photo.webp photo.jpg
```

In Go, import `github.com/rabenauge/picsetgo/formats/webp` and pass
`&webp.EncodeOptions{Quality: 85}` as `picsetgo.EncodeOptions.FormatOptions`
for lossy output. Omit the options for lossless output. The encoder uses
[go-webp](https://github.com/mayahiro/go-webp) under the [MIT license](../licenses/go-webp-LICENSE).

## Metadata

WebP reads prefer XMP when both standards contain a field. Conflicting values
produce a warning and both original packets remain accessible in `Native`.
The adapter accepts up to 16 MiB of EXIF, XMP and ICC data combined. For
repeated EXIF or XMP chunks it reads the first, exposes all copies, and
rejects edits that could leave conflicting copies. UTF-16 and UTF-32 XMP
packets with a recognized byte order are available as native data. Normalized
XMP editing uses UTF-8. WebP edits preserve compressed image and alpha data.
Timing edits change only the requested ANIM and ANMF control values.
The WebP packet size limit is independent of JPEG's APP1 segment limit.
[WebP container specification](https://developers.google.com/speed/webp/docs/riff_container)

See the [metadata adapter reference](../metadata/adapters.md) for field support and editing restrictions.
