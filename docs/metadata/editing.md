# Edit and copy fields

[Documentation](../README.md) · [Metadata](README.md)

Use `-o` to write a separate file. Without `-o`, a successful ordinary metadata edit replaces the input. [Entry edits](../collections.md) require a separate CLI output. For inspection only, see [reading metadata](reading.md).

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
