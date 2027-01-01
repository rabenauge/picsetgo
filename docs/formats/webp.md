# WebP

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: webp -->

| Operation | Support |
| --- | --- |
| Input | Still images and displayed animation frames (`.webp`), including frame decoding by [`golang.org/x/image/webp`](https://pkg.go.dev/golang.org/x/image/webp) |
| Output | WebP (`.webp`) lossless or lossy stills and animations with transparency |
| Image collections | For animated WebP, select a frame to decode its displayed canvas. `picsetgo.Decode` loads the complete animation. See [entry selection](../collections.md). |

PicSetGo recognizes the RIFF WebP signature before text format probes.
A single VP8L chunk with matching RIFF and chunk lengths goes directly to
a [specialized decoder](../../internal/vp8l/decode.go) after dimension and
memory checks. It is based on `golang.org/x/image/vp8l` v0.49.0
([license](../../internal/vp8l/LICENSE)) and combines short Huffman codes
and selected inverse transforms. Large streams with a color cache can use
an 11-bit lookup for green, length and cache codes. The extra tables use
at most 256 KiB per raster. The payload excludes the RIFF padding
byte. Extended files use the WebP container reader.

For smaller [previews](../previews.md) of single-chunk VP8L files with at
least 262,144 pixels, the decoder keeps a sliding window of transformed
pixels for backward references. It processes complete rows in batches
sized from the maximum back-reference distance and a 128 KiB target.
It reverses color transforms row by row and
samples the output with the same alpha handling as a full decode followed
by scaling. Lossy and extended still images use the regular decoding path.

## Writing

WebP preserves 8-bit RGBA samples by default (VP8L). For photos, set
`-webp-quality` from 1 to 100 to use lossy color compression (VP8).
Both modes preserve the alpha channel.

For lossless stills and animations, `-webp-low-memory` uses a streaming
compression search. It can speed up export and reduce working memory,
especially for photos. Files may be larger. This option requires quality
zero (the default) and preserves the same 8-bit RGBA samples. Animation
export still buffers the compressed frames.

Use `-webp-fast` for a faster lossless search with simpler transforms and
matches. Choose either this mode or `-webp-low-memory` at quality zero.
Both preserve alpha and hidden RGB. The fast mode can more than double
[output size on photos](../verification/2026-12-30-performance.md#encoding).

```sh
picsetgo -o sprite.webp sprite.png
picsetgo -webp-low-memory -o sprite.webp sprite.png
picsetgo -webp-fast -o motion.webp motion.apng
picsetgo -webp-quality 85 -o photo.webp photo.jpg
picsetgo -o motion.webp motion.gif
picsetgo -webp-quality 80 -o motion.webp motion.apng
```

In Go, import `github.com/rabenauge/picsetgo/formats/webp` and pass
`&webp.EncodeOptions{Quality: 85}` as `picsetgo.EncodeOptions.FormatOptions`
for lossy output. Omit the options for default lossless output or pass
`&webp.EncodeOptions{LowMemory: true}` for the streaming search or
`&webp.EncodeOptions{Fast: true}` for the fast search.
In [WebAssembly](../wasm.md#export-settings) use `picsetgoExport("webp", -1)`
for low memory and `picsetgoExport("webp", -2)` for fast lossless output.
The encoder uses
[go-webp](https://github.com/mayahiro/go-webp) under the [MIT license](../licenses/go-webp-LICENSE).

## Animated WebP

The same options apply to each frame. The first frame fills the canvas.
Later frames can replace just the changed rectangle, including areas
cleared to transparent. WebP requires even offsets, so the rectangle may
extend one pixel to the left or top. The encoder keeps a full frame when
cropping saves less than one eighth of the area or the image lacks
`SubImage`. Repeated frames retain their timing. Lossy compression operates
on each stored rectangle, so colors near its edges may vary.

The encoder rounds
cumulative playback times to milliseconds to limit drift. It rejects frame
durations above 16,777,215 ms after rounding and play counts above 65,535.
A play count of zero repeats forever. The encoder buffers compressed
frames up to the 512 MiB output limit to write the RIFF size.

Use `-animation first` or Go's `AnimationFirstFrame` for a still. For APNG
input in Go, use [DecodeAnimation](../go.md#convert-an-animation).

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
