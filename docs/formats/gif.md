# GIF

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: gif -->

| Operation | Support |
| --- | --- |
| Input | Single frames and animations (`.gif`) |
| Output | GIF and animated GIF (`.gif`) |
| Image collections | Select a playback step to get a composited canvas with earlier frame disposal applied. See [entry selection](../collections.md). |

## CLI example

```sh
picsetgo -collection motion.gif
picsetgo -entry 2 -o frame.png motion.gif
```

## GIF animation playback

The `Frames` returned by `picsetgo.Decode` contain the original partial images
with their offsets, local palettes, transparent pixels and delays. `Meta` includes `disposal` (`[]int`, one method per frame),
`loopCount` (`int`, -1 for one play, 0 for unlimited, otherwise additional
plays), `backgroundIndex` (`int`) and `globalPalette` (`color.Palette`, possibly
empty). These fields supplement `width`, `height` and `frames`.

PicSetGo checks the logical screen area and the sum of the stored frame areas
before decoding GIF pixels. Each is limited to 100 million pixels, and a GIF
can contain up to 4,096 frames.

`EncodeGIF` preserves this playback information for decoded GIFs, including
Background/Previous disposal, the global background and finite or absent loop
extensions. Nonpositive frame delays retain the existing 10-centisecond
export default. PNG export uses the first raw frame. For the excess-image-data
compatibility fallback, only that first frame is recovered and a warning is
returned; subsequent animation frames are not recovered.

The [APNG](png.md#apng-export) and [animated WebP](webp.md#animated-webp)
encoders composite GIF frames in playback order. They translate repeat
counts into total plays and preserve zero delays.

## Metadata

GIF accepts `pixelAspectRatio` values exactly representable in steps of
1/64 from 16/64 through 270/64. Remove the field to mark the ratio unknown.
GIF edits keep existing comment positions and append extra values after the
last text comment. The first comment goes before the first graphic so readers
can find it when opening the file. Changing the comment list in a GIF87a
stream promotes it to GIF89a if comments remain. An empty string stores an
empty comment. The adapter accepts up to 16,384 comments and
16 MiB of comment payloads in total. Comment edits preserve compressed frames,
palettes, timing and application extensions byte for byte. [GIF89a specification, section 24](https://www.w3.org/Graphics/GIF/spec-gif89a.txt)

See the [metadata adapter reference](../metadata/adapters.md) for field support and editing restrictions.
