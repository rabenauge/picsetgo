# PNG and APNG

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: png -->

| Operation | Support |
| --- | --- |
| Input | PNG images (`.png`), including indexed color, grayscale, truecolor, transparency and 16-bit channels. Interlaced images are supported. For APNG, `picsetgo.Decode` returns the default still image. |
| Output | PNG (`.png`), including 16-bit channels and transparency |
| Image collections | Select a frame to decode its displayed canvas. A separate default image precedes the animation and does not participate in playback. See [entry selection](../collections.md). |

## Reading and writing

```sh
picsetgo -o image.png image.tiff
picsetgo -collection animation.png
picsetgo -entry 1 -o frame.png animation.png
```

The PNG encoder writes a still image. Use [the export API](../go.md#shared-export-api) to set compression. The [animation metadata guide](../metadata/animation.md) covers APNG playback changes.

See the [metadata adapter reference](../metadata/adapters.md) for field support and editing restrictions.
