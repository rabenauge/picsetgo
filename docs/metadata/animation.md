# Animation metadata

[Documentation](../README.md) · [Metadata](README.md)

`-metadata-json` and `Metadata.Animation` report the frame count, canvas,
offsets, frame dimensions and playback timing. `duration` covers one pass
in milliseconds. `frameDurations` lists milliseconds in playback order.
For exact timing, divide each frame's `ticks` by its `timeBase` to get seconds.
Optional fields include disposal and blend modes, frame names, local metadata
and a background color in `#rrggbbaa` format.

In Go, index `Animation.FrameMetadata` in playback order. Each entry
provides `Ticks`, `TimeBase` and any available frame dimensions, local
fields, transparent index or hotspot. `FrameOffsets` locate frames on
the `CanvasWidth` × `CanvasHeight` canvas. `DisposalMethods` and
`BlendModes` describe compositing where available. IFF ANIM can supply
`FrameNames` from local `NAME` chunks. Check `LoopMode` and `LoopCount` together.
A nil count means no count was declared. An explicit zero requests
infinite playback.

```sh
picsetgo -metadata-json pointer.ani
picsetgo -set-metadata 'frame[1].frameDuration=120' -set-metadata loopCount=3 -o edited.gif input.gif
picsetgo -set-metadata frameDuration=1/60s -o edited.ani pointer.ani
picsetgo -set-metadata 'frame[0].title=Opening' -o named.iff animation.iff
```

Frame indices start at zero. In Go, set `Change.Frame` to the index and
use `metadata.Set` with `metadata.FrameDuration` or `metadata.Title`.
Omit the index on `frameDuration` to set every step. Changes apply in order.
Use integer milliseconds or a fraction of a second such as `1/60s`.
Values must fit the file's native timing exactly. `loopCount` counts complete
plays, including the first. Use `1` for once and `0` for infinite playback.
The CLI and registry edit control records while preserving encoded pixels.

| Format and registry key | Frame timing | Loop count and frame details |
|---|---|---|
| [GIF](https://www.w3.org/Graphics/GIF/spec-gif89a.txt) (`gif`) | 10 ms ticks | 0–65536 plays. The adapter converts GIF repeat counts and can insert missing graphic controls. Comments remain global. |
| [IFF ANIM](https://wiki.amigaos.net/wiki/ANIM_IFF_CEL_Animations) (`iff`) | Positive 1/60 s ticks | ANHD start times follow the edited durations. A missing first header or zero delay uses the decoder's 100 ms fallback. Direct ILBM frames can have names and local text. |
| [Windows ANI](https://www.daubnet.com/en/file-format-ani) (`ani`) | 1/60 s ticks | Each playback step references an ICO or CUR source by `sourceIndex`. Repeated uses can have different delays. CUR hotspots are reported when present. |
| [APNG](https://www.w3.org/TR/png-3/#apng-frame-control-chunk) (`png`) | Fraction of a second with 16-bit numerator and denominator | 0–2147483647 plays. A separate default image is excluded from playback. |
| [Animated WebP](https://developers.google.com/speed/webp/docs/riff_container) (`webp`) | Integer milliseconds up to 16777215 | 0–65535 plays. Frame offsets are in canvas pixels. |

IFF ANIM and ANI have no editable loop count. PNG and WebP timing edits
require an existing animation. For decoded images, `decoded.FromImage`
uses the retained playback data. Read the file directly for original
frame geometry and exact source timing.

[APNG](../formats/png.md#apng-export) and [WebP](../formats/webp.md#animated-webp)
exports recreate playback from displayed canvases. GIF disposal and offsets
are applied before encoding. Later frames may store only the changed area.
Frame dimensions and offsets describe the stored rectangles. The canvas
dimensions describe the displayed image. APNG keeps exact representable fractions.
WebP rounds frame boundaries to milliseconds. For [GIF export](../formats/gif.md#export-palettes-and-frame-sizes),
opaque snapshots can also use smaller rectangles. GIF delays use centiseconds.
Compare the saved timelines
with `picsetgo -metadata-diff original.gif output.webp`.
