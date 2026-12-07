# Atari 8-bit fixtures

`cases.json` preserves the handoff's Atari 8-bit reference data from
`formats/atari8/testdata/ts-atari8.json.gz`. Its authority is the original full
registry with installed Atari8 plugins and backing TypeScript plugins, rather
than a reimplemented oracle. No expected results were changed.

Embedded byte buffers were extracted into native `.gr8`, `.gr9`, `.mic`, `.pic`,
and `.raw` files, with `.bin` files for indices, charset/screen memory, and color
registers. RGBA analysis/conversion sources are lossless PNGs. The package-local
`reference_test.go` loader expands `$binary` and `$rgbaPNG` references. Expanding
all references reconstructs the original JSON values exactly, including empty
versus absent buffers and hidden RGB values in transparent pixels.

There are 279 referenced image/component assets, including 42 PNG sources. Cases
cover 113 explicit decodes, 51 encodes, 48 analyses, 81 conversions, 10 probes,
and 8 automatic decodes; the complete 17-mode catalog and PAL/NTSC palettes are
also preserved. The `sources` hashes and `installedBackingDrift` value retain
the provenance recorded in the handoff. Malformed native images are intentional
rejection fixtures.

The imported implementation retains the fork's API and limitations: raw input
requires an explicit mode, automatic RGBA-to-charset conversion is unavailable,
and charset encoding writes screen memory while retaining the charset as a
companion. Atari conversion accepts the documented dither names but performs
quantization without dithering. Native encoding does not itself establish
strict export approval. The existing `formats/atari8scr` decoder is separate.
