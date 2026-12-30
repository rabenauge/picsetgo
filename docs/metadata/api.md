# Metadata API

[Documentation](../README.md) · [Metadata](README.md)

The [format matrix](matrix.md) shows normalized operations and dedicated
native patches. See [runnable examples](../../examples/README.md) for
document inspection, XMP exchange, privacy checks and retro colors.

The optional `github.com/rabenauge/picsetgo/metadata` core uses only the
Go standard library. The `metadata/all` package provides a ready-to-use
registry with file detection. It includes the Camera RAW importer, which
also registers that decoder with PicSetGo.

```go
import (
    "github.com/rabenauge/picsetgo/metadata"
    "github.com/rabenauge/picsetgo/metadata/all"
)

registry, err := all.NewRegistry()
if err != nil {
    return err
}
m, err := registry.ReadFile(ctx, "", "source.jpg")
if err != nil {
    return err
}
plan, err := registry.MapToFormat(m.Fields, "png", metadata.TransferOptions{Strict: true})
if err != nil {
    return err
}
err = registry.RewriteFile(ctx, "png", "target.png", "result.png", plan.Patch)
```

## Choosing a metadata operation

| Goal | Go API | Result |
| --- | --- | --- |
| Inspect the original container | `Read`, `ReadFile` | Normalized fields, available technical details and native blocks |
| Change fields without encoding pixels | `Validate`, then `Update`, `UpdateFile` or `RewriteFile` | The writer applies a patch to the original format |
| Remove selected values | `RemoveFile` or a `metadata.Remove` patch | The selected fields disappear from subsequent reads |
| Copy, merge or clear groups | `MapToFormat`, `PlanMerge`, `PlanClear` | A proposed patch to review and apply |
| Remove sensitive data | `Sanitize`, `SanitizeFile` | [Privacy cleanup](privacy.md) according to the requested actions |
| Transfer fields while encoding pixels | `PlanConversion`, `decoded.EncodeBytes` | [Conversion policy](transfer.md) with skipped fields and warnings |

Read `Metadata.Fields` for the original order of normalized strings.
See [native tag mappings](fields.md#how-fields-map-to-native-tags)
and [raw blocks](reading.md#native-blocks) for their sources.
An absent key, an empty string and a removal are distinct. A patch
leaves omitted fields unchanged. `Set` replaces values, `Add` appends
where supported and `Remove` deletes the field. See
[patch validation](editing.md#validate-a-patch-in-go) for a Go example.

## JSON sidecars and directory walks

```go
// Use the registry and the metadata read above.
data, err := metadata.ExportJSON(m)
if err != nil {
    return err
}
patch, err := metadata.ImportJSON(data)
if err != nil {
    return err
}
return registry.RewriteFile(ctx, "", "target.jpg", "restored.jpg", patch)
```

See [sidecar semantics](sidecars.md) for sensitive fields, exclusions
and the 16 MiB limit. Import prepares ordered `Set` changes. The registry
checks that the destination accepts every change before writing.

To inventory PNG files, walk the tree once and reuse the registry.
The callback receives a relative path. A callback error or context
cancellation stops the walk. Return `nil` after recording a file error
to keep going.

```go
return metadata.WalkFiles(ctx, "photos", "*.png", true, func(rel string) error {
    m, err := registry.ReadFile(ctx, "", filepath.Join("photos", rel))
    if err != nil {
        return err
    }
    fmt.Println(rel, m.Fields[metadata.Title])
    return nil
})
```

## Compare two files

```go
before, err := registry.ReadFile(ctx, "", "original.jpg")
if err != nil {
    return err
}
after, err := registry.ReadFile(ctx, "", "public.webp")
if err != nil {
    return err
}
for _, row := range metadata.Diff(before, after) {
    fmt.Println(row.Status, row.Path, row.Before, row.After)
}
```

`metadata.Diff` returns a sorted `[]metadata.Difference`. The CLI
`-metadata-diff-json` and [WebAssembly](../wasm.md#metadata) use the
same array. A changed title produces a row like this.

```json
{"path":"title","status":"changed","before":["Draft"],"after":["North Sea"]}
```

Statuses are `preserved`, `changed`, `added` and `lost`. Lists preserve order.
A missing side is `null`, distinct from a present empty value `[""]`.
The comparison covers normalized global and frame fields, orientation,
DPI, preview count, color primaries, transfer function, ICC size and SHA-256,
frame count, durations and play count. File reads use the default page or
part. Use `Collection.Metadata(i)` for a selected entry.

Results can reveal GPS coordinates, serial numbers and other private
values. Raw packets, private tags, source conflicts and pixels are outside
this comparison. A match does not establish byte identity or anonymity.

## File and stream operations

An empty format requests content detection for file operations. For
random-access input, `all.Detect(ctx, readerAt, size)` returns a registry key
without moving the stream position. It probes Camera RAW before classic
TIFF and limits the leading file type box to 1 MiB. The adapter validates
the actual file. For a smaller dependency set, register individual adapters
on a zero-value `metadata.Registry` and pass explicit keys, or provide your
own detector with `metadata.NewRegistry(detect)`. The stream methods
`Read` and `Update` always take explicit format keys.

A registry can serve concurrent requests on independent streams. Pass
a context to cancel work. The caller owns the streams and must discard
partial output on error. Use separate input and output streams for
`Update`. Some adapters buffer bounded input while others use seekable
inputs to skip pixel data.

For adapters with `CanRewriteLosslessly`, writers copy the encoded pixel
payloads, preserve untouched metadata and update affected sizes, offsets
and checksums. A writer that cannot perform a lossless edit returns an
error. There is no automatic fallback to decoding and re-encoding pixels.

Use `registry.UpdateFile(ctx, "", path, patch)` for in-place edits or
`registry.RemoveFile(ctx, "", path, metadata.Comments)` for field removal.
File writes stage a temporary file in the destination directory and call
`os.Rename` after a successful rewrite, sync and close. Atomic replacement
depends on the platform and filesystem. Existing destinations must be
regular files. Replacement preserves permission bits but creates a new
file, so ownership, hard links and extended attributes may change.
Use a separate destination when these attributes must be retained.

`MapToFormat` returns the proposed patch and a `Skipped` list with reasons.
Use `metadata.TransferOptions{Fields: []metadata.Field{metadata.CameraModel, metadata.LicenseURL}}`
for a selection or `metadata.TransferOptions{All: true}` for all portable
fields including private information. The two options are mutually exclusive.
The zero value keeps the seven-field default.
The writer checks additional constraints of the actual target file.

Use `registry.SanitizeFile` for [privacy cleanup](privacy.md).
Combine actions with bitwise OR. An empty format requests detection, and
equal source and destination paths request staged in-place replacement.

```go
actions := metadata.RemovePersonalData | metadata.KeepCopyright
err = registry.SanitizeFile(ctx, "", "photo.jpg", "public.jpg", actions)
```

For streams, call `registry.Sanitize(ctx, "jpeg", src, dst, actions)` with
separate streams and discard any partial output on error. Check
`Capabilities.CanSanitize` for adapter support. The adapter checks the
specific file layout during cleanup.

For an image conversion, import `github.com/rabenauge/picsetgo/metadata/decoded`.
Given the registry and source metadata `m` above and a decoded image `img`
from the same source, use the following call for a strict PNG export.

```go
data, plan, err := decoded.EncodeBytes(ctx, registry, img, "png", decoded.EncodeOptions{
    Source: m,
    Transfer: metadata.ConversionOptions{
        Policy: metadata.PolicyPreserve,
        Strict: true,
    },
})
if err != nil {
    return err
}
```

`data` holds the converted file. Check `plan.Warnings` for preview and
playback changes. Inspect `plan.Skipped` for reasons even on a strict
failure, which returns no bytes. Each skipped field has an optional
`Frame` index and a `Path()` method. For a custom selection use
`Policy: metadata.PolicyCustom` and `Fields: []metadata.Field{metadata.Title, metadata.Authors}`.
To plan changes separately, call `registry.PlanConversion(src, dst, options)`
with the metadata of a freshly encoded destination. Include its animation
and preview details for comparison. Missing animation metadata describes
a still image. Its format key and frame fields determine which fields
can be transferred. If `plan.CopyICC`
is true, apply `registry.SetICCProfile` with `src.Color.ICCProfile` after
the field patch, even when the patch is empty. The writer validates the
profile against the encoded file. `decoded.EncodeBytes` handles both steps.

## Select a native entry

`registry.ForEntry(key, index)` returns a separate registry for a zero-based
page in DCX, TIFF, BigTIFF or JPEG XR, a JPEG view in [MPO](../formats/mpo.md), a part
in OpenEXR, an image in [XISF](../formats/xisf.md), a frame in [SER](../formats/ser.md), an image HDU in [FITS](../formats/fits.md#metadata), or a texture in [GTX and XTX](textures.md#gtx-bflim-xtx-and-txtr), [GXT](textures.md#playstation-vita-gxt), [CTPK](textures.md#nintendo-3ds-bclim-and-ctpk), [GNF](textures.md#playstation-4-gnf) or [BNTX](textures.md#nintendo-switch-bntx). Use the
native index, such as a BNTX texture's `SourceIndex`. A single texture can
have several entries for its layers and mip levels.

```go
view, err := registry.ForEntry("mpo", 1)
if err != nil {
    return err
}
m, err := view.ReadFile(ctx, "mpo", "stereo.mpo")
if err != nil {
    return err
}
fmt.Println(m.PageCount, m.MPF)
```

If you already have a [collection](../collections.md), use `c.Metadata(i)`
with the collection entry index. It selects the native record for you.

## More operations

See [adapter behavior](adapters.md), [patch validation](editing.md#validate-a-patch-in-go), [decoded snapshots](reading.md#inspect-an-already-decoded-image) and [field definitions](fields.md).
