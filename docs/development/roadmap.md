# Roadmap

[Documentation](../README.md) · [Development](README.md)

The next release is **0.6.4**. Its focus is animation export, metadata
workflows and [measurable performance improvements](../verification/2026-12-30-large-images.md). See the
[changelog](../../Changelog.md) and [AVIF and JPEG XL checks](../verification/2026-12-30-export-codecs.md).

## Metadata

See the [format matrix](../metadata/matrix.md) and [adapter limitations](../metadata/adapters.md)
for current support. The following items are open beyond 0.6.4.

- Extend the [RAW reference tests](../testing.md#camera-raw-preview-import)
  to additional camera families. Keep edits in [XMP sidecars](../metadata/sidecars.md)
  until sensor data, previews and maker notes can be preserved reliably.
- Assess standard metadata storage for [raw J2K](../formats/jpeg2000.md).
  Use JP2 for embedded metadata today.
- Add real-world RGFX, CD-i IMAG and Maya CIMG samples to complement
  the structural tests. Check variant-specific text rules before adding writers.
- Verify [VTF](../metadata/textures.md#valve-vtf) sampler changes against
  independent readers before enabling edits.

## Planned input format support

- SVG (`.svg`)
- Macintosh PICT (`.pict`, `.pct`)
- Additional IFF formats

## Planned features

- Support more output formats.
- Preserve the display aspect ratio of non-square pixels in C64 Multicolor
  and Amiga PAL modes.
- Scale pixel art by 2×, 4× or 8× using nearest-neighbor sampling.
- Let CLI and Wails users choose the interpolation method for previews.
