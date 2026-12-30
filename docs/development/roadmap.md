# Roadmap

[Documentation](../README.md) · [Development](README.md)

The next release is **0.6.4**. Its focus is animation export, metadata
workflows and measurable performance improvements. See the
[changelog](../../Changelog.md) and [AVIF and JPEG XL checks](../verification/2026-12-30-export-codecs.md).

Planned input format support:

-  SVG (`.svg`)
-  Macintosh PICT (`.pict`, `.pct`)
-  more IFF formats
-  much more ;)

Planned features:

-  more target formats
-  Retro Aspect Ratio Preservation: Non-square pixel correction (e.g., C64 Multicolor 2:1 or Amiga PAL modes).
-  Integer Pixel-Art Scaling: Sharp Nearest-Neighbor upscaling (2x, 4x, 8x) without color bleeding.
-  Selectable Interpolation for Previews: Fast, optimized scaling for sharp previews in CLI or Wails.
