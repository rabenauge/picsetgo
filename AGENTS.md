# PicSetGo

## Project focus

PicSetGo is primarily a library for loading and saving images and managing
metadata. Use these priorities to guide development and feature proposals.

- **Loading** – Support more image formats and variants. Pay attention to
  compatibility, load times and memory usage.
- **Saving** – Expand encoder support. When converting images, preserve
  image quality, bit depth, transparency and animation as far as the
  target format allows.
- **Metadata** – Support reading, writing, transferring and selectively
  removing metadata. When editing metadata, preserve the encoded image
  data and all untouched metadata whenever possible.

Keep the Go, CLI and WebAssembly interfaces consistent wherever practical.

Image editing is a low priority. Previews and necessary color conversions
are useful when they support loading or saving images. Filters, effects,
retouching and extensive color correction fall outside the project's
main focus.

## Documentation

Whenever you add, extend, change or remove a format, format variant or
feature, update the affected documentation in the same change.

- Keep `README.md`, `Changelog.md`, the format guides and the Go, CLI,
  WebAssembly and metadata documentation consistent with the implementation.
  Include `doc.go` and `metadata/doc.go` where applicable.
- Keep `Changelog.md` entries short and omit links to benchmarks and
  verification reports under `docs/verification/`.
- Keep the metadata guides in English under `docs/metadata/`. Link to the
  relevant guide from `docs/metadata/README.md`. Track open metadata work
  in `docs/development/roadmap.md`.
- Update examples, supported operations and known limitations to reflect
  the new behavior.
- Run `make docs` to refresh the format table and generated counts, then
  run `make docs-check` to verify the documentation.
