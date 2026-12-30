# Edit and copy fields

[Documentation](../README.md) · [Metadata](README.md)

Use `-o` to write a separate file. Without `-o`, a successful ordinary metadata edit replaces the input. [Entry edits](../collections.md) require a separate CLI output. For inspection only, see [reading metadata](reading.md).

For a directory of copies or a JSON backup, see [sidecars and batches](sidecars.md).

## Inspect and edit metadata

```sh
picsetgo -metadata photo.jpg
picsetgo -metadata-json picture.iff
picsetgo -set-title "Landscape" -set-copyright "Copyright 2026" -o titled.iff picture.iff
picsetgo -set-author "Bodo Hinüber" -add-metadata "authors=Ada" -o credits.png picture.png
picsetgo -set-metadata "description=North Sea" -remove-metadata comments -o edited.png picture.png
picsetgo -copy-metadata source.jpg -o result.png target.png
picsetgo -metadata-strict -copy-metadata source.jpg -o result.iff target.iff
```

**Edits replace the input file unless you specify a separate destination
with `-o`.** The output always keeps the edited image's format and encoded
pixel data, regardless of the destination extension. Use metadata edit flags
separately from conversion, preview and `-info` options.

Use `-set-metadata field=value`, `-add-metadata field=value` and
`-remove-metadata field` in the desired order. An empty value such as
`-set-title=""` sets an empty string where supported. The shared field names
are `title`, `authors`, `comments`, `copyright`, `description`, `keywords`
and `software`. See [Metadata API](api.md) for format restrictions.

By default, `-copy-metadata` copies the seven global fields above. Use
`-metadata-fields` to replace that selection with a comma-separated list.
The special selection `all` includes **GPS coordinates, camera and lens serial
numbers, capture dates, contact details and identifiers** when present.
Review the source before sharing a copy.

```sh
picsetgo -copy-metadata source.jpg -metadata-fields cameraModel,iso,licenseURL,rating -o result.png target.png
picsetgo -copy-metadata source.jpg -metadata-fields all -metadata-strict -o result.webp target.webp
```

A copy replaces selected values present in the source, then applies explicit
edits in command order. Unselected target fields and fields missing from the
source remain unchanged. The selection covers shared text, descriptive
fields, rights, equipment, capture settings, dates, GPS and print resolution.
Native packets, frames, orientation, color space and pixel layout stay with
the target. The CLI warns about fields the destination cannot represent and
fails if none can be copied. `-metadata-strict` aborts on any skipped field.
File-specific write errors always abort the operation. Ordinary field
removal can leave old bytes in the file.

## Edit IFF metadata

The [IFF adapter](reading.md#iff-metadata) edits ILBM, ACBM, PBM, RGB8,
RGBN, DEEP and ANIM in place or in a separate copy. These commands create
a copy, then read back the title, comments and pixel aspect ratio.

```sh
picsetgo -set-title "Harbor" -add-metadata "comments=Evening" -set-metadata pixelAspectRatio=10:11 -o edited.deep picture.deep
picsetgo -metadata-json edited.deep
```

| Field | IFF chunk | Supported edits |
| --- | --- | --- |
| `title`, `authors`, `copyright` | `NAME`, `AUTH`, `(c) ` | Set or remove one value per field, up to 255 bytes each. |
| `comments` | `ANNO` | Set, append or remove comments. Repeated comments keep their order. |
| `pixelAspectRatio` | `DGBL` for DEEP, otherwise `BMHD` | Set the physical width and height of a pixel as two integers from 1 to 255. |
| `frameDuration` | `ANHD` in ANIM | Use a [duration](animation.md) that fits a whole number of 60 Hz ticks, such as `1/60s` or `100` (milliseconds). |

Use printable ASCII and line feeds for text. For RGB8, RGBN and DEEP, the
reader strips trailing NUL bytes from normalized text and keeps the original
bytes in `native`. The `TEXT` chunk is available only in `native`.

Global text belongs to the outer FORM. For ANIM, set `Change.Frame` in Go
or use a CLI field such as `frame[0].title` to edit a direct ILBM frame.
Pixel aspect ratio is global and uses the first frame's bitmap header in
ANIM. Editing these fields preserves the encoded image data and unrelated
chunks, including their padding.

## Merge and clear metadata

```sh
picsetgo -merge-metadata source.jpg -o merged.png target.png
picsetgo -merge-metadata source.jpg -metadata-fields authors,keywords -merge-mode union -o merged.png target.png
picsetgo -merge-metadata source.jpg -metadata-groups camera,lens -merge-mode replace -metadata-strict -o merged.png target.png
picsetgo -clear-metadata gps,location -o edited.jpg photo.jpg
picsetgo -clear-metadata descriptive -metadata-frame 0 -o edited.iff animation.iff
```

Merge and clear edit the target in place unless you supply `-o`. Use each
operation separately. By default merge considers title, authors, description,
copyright, comments, keywords and software. `-metadata-fields` selects fields
by name. `-metadata-groups` selects whole groups. Combining them selects
their union. Both operations work on global fields by default. An explicit
`-metadata-frame` selects one zero-based frame on both sides.

| `-merge-mode` | Behavior |
|---|---|
| `keep` (default) | Fill missing fields. An explicitly empty value counts as present. |
| `replace` | Replace the target values for each selected source field. |
| `union` | Keep the target order and append distinct source values for repeatable fields. Single-value fields keep their existing value. |
| `error` | Abort the whole edit on different values for a shared field. |

The groups are `descriptive`, `rights`, `camera`, `lens`, `gps`, `location` and
`custom`. Explicit `all` includes GPS, serial numbers and copyright. Technical,
animation and texture declarations and unknown vendor fields stay untouched.
`-metadata-strict` rejects the entire edit if a selected value cannot be
represented. The CLI reports conflicts and skipped fields. Clearing normalized
fields is for editing. Use the [privacy options](privacy.md) to clean native packets
and redundant copies.

In Go, `Registry.PlanMerge(source, target, metadata.MergeUnion, opts)` and
`Registry.PlanClear(target, opts)` take `metadata.EditOptions`. Inspect the
returned `EditPlan` for conflicts, unchanged fields and skips. On success
pass its `Patch` to `Registry.Update` or `Registry.RewriteFile` for the target.
Planning leaves both inputs untouched.

## Validate a patch in Go

Adapters advertise operations per field. This PNG patch sets an empty title,
appends an author and removes the comment field. Supply the original stream
positioned at the start and a separate output writer.

```go
patch := metadata.Patch{
    {Op: metadata.Set, Field: metadata.Title, Values: []string{""}},
    {Op: metadata.Add, Field: metadata.Authors, Values: []string{"Ada"}},
    {Op: metadata.Remove, Field: metadata.Comments},
}
err := registry.Update(ctx, "png", src, dst, patch)
```

`Update` checks the whole patch before passing the source and destination
streams to the writer. Use a separate destination and discard partial output
if writing fails. Callers can distinguish unsupported operations and invalid
patches with `errors.Is`.

## Native colors and screen attributes

These operations can change displayed colors. They leave the encoded bitmap
or bitplanes and unrelated metadata untouched. Ordinary field transfers and
privacy cleanup never invoke them. Supply one JSON patch per input and
write to a separate destination.

```sh
printf '%s\n' '{"colorRegisters":[{"index":1,"value":16711680}]}' > palette.json
picsetgo -native-metadata palette.json -o recolored.iff original.iff
printf '%s\n' '{"attributes":[{"index":0,"value":71}]}' > cell.json
picsetgo -native-metadata cell.json -o changed.scr screen.scr
```

| Input | Go writer | JSON properties |
| --- | --- | --- |
| [ILBM, ACBM, PBM and ANIM](../formats/retro/amiga.md) | `iff.RewritePalette` | `colorRegisters` with packed RGB values or a complete `palette`. Optional zero-based ANIM `frame` with its own CMAP. |
| [DEGAS and NEOchrome](../formats/retro/atari.md) | `retro.RewriteAtari` | `colorRegisters` with full native 16-bit words or the complete visible `palette` on the ST color grid. |
| [Art Studio, Doodle and Koala](../formats/retro/c64.md) | `retro.RewriteScreen` | `screen` cells. Where stored, `loadAddress`, `borderColor`, `backgroundColor` and `colorRAM`. |
| [ZX Spectrum SCR](../formats/retro/zx-spectrum.md) | `retro.RewriteScreen` | `attributes` cells, including ink, paper, brightness and flash bits. |

Cell and register lists require explicit zero-based `index` and `value`.
Missing components, out-of-range values and repeated indices fail before
output. No component is inserted or resized. Atari 8-bit Graphics 0 has no
stored palette. Native patches are unavailable for that layout.
