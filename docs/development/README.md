# Development

[![Minimum Go version](https://img.shields.io/github/go-mod/go-version/rabenauge/picsetgo)](../../go.mod)
[![Go tests](https://github.com/rabenauge/picsetgo/actions/workflows/tests.yml/badge.svg?branch=main&event=push)](https://github.com/rabenauge/picsetgo/actions/workflows/tests.yml)
[![Documentation checks](https://img.shields.io/github/actions/workflow/status/rabenauge/picsetgo/docs.yml?branch=main&label=docs)](https://github.com/rabenauge/picsetgo/actions/workflows/docs.yml)
[![Browser converter deployment](https://img.shields.io/github/actions/workflow/status/rabenauge/picsetgo/pages.yml?branch=main&label=demo)](https://github.com/rabenauge/picsetgo/actions/workflows/pages.yml)

[PicSetGo](../../README.md) · [Documentation](../README.md)

## Contributing

Help is always welcome! Contributions can include new format decoders,
improvements to existing decoders, tests, documentation, bug reports, test images and
feature suggestions.

## Testing

Run `go test ./...` for the host platform or `go test -race ./...` for
concurrency checks. With cgo enabled, the [native preview tests](../testing.md#bounded-previews)
require a C compiler, `pkg-config` and development files for libjpeg and
libpng 1.6. Use `CGO_ENABLED=0 go test ./...` for the pure Go suite.

The [WebAssembly and browser tests](../testing.md#browser-converter)
run separately. The bridge tests use Node.js. The browser integration test
uses headless Chromium on Linux.
See [Testing picsetgo](../testing.md) for coverage and fuzzing commands.
Run `make benchmark` for the [image I/O and metadata benchmarks](../testing.md#benchmarks).
Use [benchmark comparisons](../testing.md#benchmark-comparisons) for changes
to encoders or decoders. Run [`make benchmark-decoders`](../testing.md#decoder-performance)
to measure decoding against ImageMagick, libvips and Qt.
See the [AVIF and JPEG XL checks](../verification/2026-12-30-export-codecs.md)
for an example of comparing decoded channels across bit depths.

Real NewIcon/GlowIcon and DDS regression files are compared with independent
image references. Their pinned sources, licenses and reference-generation
instructions are documented in [the regression corpus](../../testimgs/regression/README.md).
The Go tests use the committed files without network or Python dependencies.
Sources and license status for the formerly ignored test images are documented in
[testimgs/SOURCES.md](../../testimgs/SOURCES.md).

## How the packages fit together

The [architecture overview](architecture.md) follows an image from detection to export and explains how metadata adapters, the CLI and the WebAssembly bridge use the registries.

## Codec development

- [Register a decoder](adding-decoders.md)
- [Register an encoder](adding-encoders.md)
- [Registry and capabilities](../capabilities.md)
- [Roadmap](roadmap.md)

## Documentation

Keep user guides in English. Put a format's examples, variants and limitations in its guide under `docs/formats/`. The guide declares the registry keys it covers in a single HTML comment such as `<!-- formats: ico cur ani -->`. Each key belongs to one guide. Related formats can share a page.

Run `make docs` after changing a codec, adapter or guide assignment. It updates
the [format table](../formats/README.md), [metadata matrix](../metadata/matrix.md), the import and export badges there
and in the [project README](../../README.md), the registry count in
[the Go package documentation](../../doc.go) and the capability totals in
[the metadata guide](../metadata/README.md). Commit the updated files together.

Document current metadata behavior and examples in [the English guides](../metadata/README.md).
Track planned changes in the [metadata roadmap](roadmap.md#metadata).
The metadata totals count each adapter key once, even when several codec
keys use the same adapter. For example, APNG uses the PNG adapter.

The totals count each format key marked **Yes** once per column. XYZE counts
as an import through Radiance. Optional HEIC decoding and metadata-only keys
do not contribute to the default build totals.

Use `make docs-check` to verify the totals, table, relative links, heading
fragments and reachability from the project README without writing files.
These checks also run in the default Go test suite. Use inline Markdown
links and headings beginning with `#` so they can be checked.

## Project history and verification

- [Original Camera RAW implementation plan](../camera-raw-preview-plan.md) (historical document in German)

- [Decoder limits](../verification/2026-12-21-decoder-limits.md)
- [Metadata coverage](../verification/2026-12-22-metadata-coverage.md)
- [Metadata round trips](../verification/2026-12-22-metadata-roundtrip.md)
