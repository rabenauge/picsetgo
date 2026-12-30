# PNG and APNG

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: png apng -->

| Operation | Support |
| --- | --- |
| Input | PNG images (`.png`), including indexed color, grayscale, truecolor, transparency and 16-bit channels. Interlaced images are supported. For APNG, `picsetgo.Decode` returns the default still image. |
| Output | PNG stills (`.png`) and APNG animations (`.apng`) with 8- or 16-bit channels and transparency |
| Image collections | Select a frame to decode its displayed canvas. A separate default image precedes the animation and does not participate in playback. See [entry selection](../collections.md). |

## Reading and writing

```sh
picsetgo -o image.png image.tiff
picsetgo -o animation.apng input.gif
picsetgo -format apng -o animation.png input.webp
picsetgo -collection animation.png
picsetgo -entry 1 -o frame.png animation.png
```

PicSetGo accelerates non-interlaced RGB8 and RGBA8 images of at least
65,536 pixels with consecutive image data chunks. This includes RGB
transparency keys and common metadata such as text, EXIF and ICC profiles.
The reader checks chunk CRCs and the zlib checksum and preserves straight
RGB values even under zero alpha. Other layouts, including interlaced
images, 16-bit samples and APNG containers, use Go's standard PNG decoder.

When reducing a supported RGB8 or RGBA8 image, the [preview API](../previews.md)
retains two decoded rows and the output raster. It checks the complete
compressed stream even for a one-pixel preview. The full source dimensions
still determine the decode limits.

The PNG encoder writes a still image. Use [the export API](../go.md#shared-export-api) to set compression. The [animation metadata guide](../metadata/animation.md) covers APNG playback changes.

For `*image.NRGBA` stills, PicSetGo reads strided rows directly and drops
the alpha bytes only on fully opaque images. PNG and APNG share the row
filters and reuse scanline storage and chunk headers.

For opaque `*image.NRGBA64` and `*image.RGBA64` stills, the encoder reads
16-bit RGB directly from the source buffer. It writes transparent images
row by row, retaining all 16 bits of straight RGBA, including RGB under
zero alpha in `*image.NRGBA64`. It converts premultiplied `*image.RGBA64`
samples to straight alpha at 16-bit precision.

## APNG export

The built-in `apng` encoder accepts the same compression options as `png`.
The first frame fills the canvas and doubles as the default image. Later
frames replace the rectangle enclosing the changes, including pixels
that become transparent. Repeated frames replace one pixel to keep
their own timing. The encoder reuses row buffers and the compressor
across frames. An input without frames
produces a regular PNG. `picsetgo.DecodeAnimation` reads playback, excluding
a separate poster. Both variants use the `png` metadata adapter.

Durations must fit a fraction of a second with a 16-bit numerator and
denominator after reduction. The encoder rejects unrepresentable durations
and play counts above 2,147,483,647. See the [PNG specification](https://www.w3.org/TR/png-3/)
and the [Go example](../go.md#convert-an-animation).

See the [metadata adapter reference](../metadata/adapters.md) for field support and editing restrictions.
