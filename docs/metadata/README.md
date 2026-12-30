# Metadata

[![Go Reference for metadata](https://pkg.go.dev/badge/github.com/rabenauge/picsetgo/metadata.svg)](https://pkg.go.dev/github.com/rabenauge/picsetgo/metadata)
[![Supported metadata fields](https://img.shields.io/badge/metadata-fields-0F766E)](fields.md)
[![Privacy cleanup](https://img.shields.io/badge/privacy-cleanup-475569)](privacy.md)

[PicSetGo](../../README.md) · [Documentation](../README.md)

Read and edit metadata in the original container, or choose what to carry over when converting to another format. An ordinary metadata rewrite preserves the encoded image data. Removing an active field can leave old bytes in the file. Use [privacy cleanup](privacy.md) when those bytes matter.

| Task | Guide |
| --- | --- |
| Inspect fields, sources, conflicts and technical details | [Read source metadata](reading.md) |
| Compare two files, including frame timing and ICC profiles | [Metadata comparison](api.md#compare-two-files) |
| Back up fields, restore them from JSON or process directories | [Sidecars and batches](sidecars.md) |
| Write, copy, merge or clear values | [Edit and copy fields](editing.md) |
| Choose descriptive, camera, GPS and rights fields | [Field reference](fields.md) |
| Transfer metadata during image conversion | [Conversion policies](transfer.md) |
| Remove personal information from an existing file | [Privacy cleanup](privacy.md) |
| Inspect or replace an ICC profile and read HDR data | [Color management](color-management.md) |
| Change timing or loop counts | [Animation metadata](animation.md) |
| Inspect texture layouts and declarations | [Texture metadata](textures.md) |
| Work with one page, view, part, texture or playback step | [Image collections](../collections.md) |
| Use the Go registry | [Metadata API](api.md) |
| Check format restrictions | [Adapter reference](adapters.md) · [Query capabilities](../capabilities.md#query-metadata-capabilities) |

## First commands

```sh
picsetgo -metadata photo.jpg
picsetgo -set-title "North Sea" -o titled.jpg photo.jpg
picsetgo -remove-gps -o public.jpg photo.jpg
```

With a separate output path each command can start from the same original. For a browser workflow, see [metadata transfer in WebAssembly](../wasm.md#metadata-transfer).
