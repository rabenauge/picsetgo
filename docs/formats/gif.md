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

## Export palettes and frame sizes

For opaque `*image.NRGBA` photos, the encoder chooses the same deterministic
sample positions while skipping color conversion for unsampled pixels.
The palette, frame timing and transparency rules stay the same.

```sh
picsetgo -pixel-report -o poster.gif photo.png
picsetgo -o animation.gif animation.apng
picsetgo -metadata-json animation.gif
```

Stills and animation frames reuse existing indexed pixels. Direct-color
inputs retain up to 256 distinct GIF colors exactly after reduction to
8-bit channels and binary alpha. Zero alpha maps to one transparent entry
and other alpha values become opaque. For additional colors, the encoder
uses deterministic sampling and median cut. Complex photographs can use
a 128-entry table to reduce compressed size. Small details can lose color.
Use PNG or APNG for full RGBA.

For APNG, WebP and caller-supplied frames with an empty format key,
opaque full canvases can store only the changed area after the first frame.
The encoder drops unused trailing palette entries from these cropped frames
while preserving pixel indices and the original source palette.
An identical frame uses one pixel and retains its own playback step. Transparent
snapshots retain their original bounds. GIF input and retro palette
animations retain raw frame geometry. [Pixel reports](../pixel-reports.md)
compare GIF output against full snapshots after compositing.
See the [benchmark results](../testing.md#benchmark-comparisons).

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
extensions. Negative delays and zero delays default to 10 centiseconds.
ANI input retains explicit zero delays. GIF export reads `AnimationFrame.Delay`
and rejects delays above 65,535 centiseconds. PNG export uses the first raw frame. For the excess-image-data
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
