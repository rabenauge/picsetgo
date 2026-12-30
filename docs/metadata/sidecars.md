# Metadata sidecars and directory batches

[Documentation](../README.md) · [Metadata](README.md) · [CLI](../cli.md)

## Save and restore fields

Use a JSON sidecar to keep normalized values outside an image. This example
adds a title and two authors, saves the fields and restores them on a copy.

```sh
picsetgo -set-title Harbor -set-author Ada -add-metadata authors=Sam -o labeled.png photo.png
picsetgo -export-metadata-json -o labeled.json labeled.png
picsetgo -import-metadata-json labeled.json -o restored.png photo.png
picsetgo -metadata-diff labeled.png restored.png
```

Omit `-o` on export to print JSON. Sidecar export requires a new file.
**Single-file import without `-o` replaces the input** after a successful
metadata rewrite. The encoded image data stays in its original format.

```json
{
  "version": 1,
  "fields": {"authors": ["Ada", "Sam"], "title": ["Harbor"]}
}
```

Each key replaces all values of that field in order. Missing keys leave
existing values alone. Use `[""]` for one empty string or
[`-remove-metadata`](editing.md) to delete a field. For per-frame text,
add `"frameFields": [{}, {"title": ["Second frame"]}]` at the top level.
The array index is the zero-based frame number.

The limit is 16 MiB of UTF-8 JSON. Unknown fields, protected fields, null
values and empty value arrays fail import. A full `-metadata-json` report
with `fields` or `frameFields` can also supply values. Only those two
sections are imported. The destination adapter validates the entire patch,
including frame and multi-value support. Remove unsupported keys from a
copy of the sidecar before retrying.

Sidecars include recognized unprotected fields, **including personal data
such as GPS coordinates and serial numbers**. Keep the originals for native
blocks, ICC profiles, animation controls and format-specific information.
For publication, see [privacy cleanup](privacy.md).

## Inspect a tree and prepare copies

```sh
picsetgo -metadata-batch -recursive -metadata-glob '*.jpg' -metadata-json photos > inventory.jsonl
picsetgo -metadata-batch -recursive -metadata-glob '*.jpg' -remove-gps -o public photos
picsetgo -metadata-batch -recursive -metadata-glob '*.png' -set-author Ada -o credited artwork
```

The default walk visits regular files in one directory in lexical order.
`-recursive` includes subdirectories. Symlinks are skipped.
`-metadata-glob` uses Go's `filepath.Match` on each base name. Quote the
pattern so the shell leaves it intact. Input format detection uses content.

Use `-metadata` for human-readable output or `-metadata-json` for one JSON
object per line with `path` and either `metadata` or `error`. The `metadata`
object can include raw native blocks. Keep inventory files outside the
source tree.
A bad file leaves successful results in place. The command continues,
prints counts on stderr and returns a nonzero exit status for any failure
or an empty selection. A directory traversal error stops the walk.

## Keep a sidecar per image

```sh
picsetgo -metadata-batch -recursive -metadata-glob '*.png' -export-metadata-json -o backup originals
picsetgo -metadata-batch -recursive -metadata-glob '*.png' -import-metadata-json backup -o restored originals
```

For `originals/day1/boat.png`, these commands write
`backup/day1/boat.png.json` and `restored/day1/boat.png`.
Pass a single JSON file instead of the backup directory to apply the
same fields to every image.

Batch writes require a separate output directory outside the input tree.
Each result keeps its relative path. Existing files are skipped with an
error. Batch mode supports inspection, sidecars, ordinary field edits,
copy, merge, clear and privacy operations. Use one operation per invocation.

See the [Go API](api.md#json-sidecars-and-directory-walks) and
[WebAssembly examples](../wasm.md#metadata).
