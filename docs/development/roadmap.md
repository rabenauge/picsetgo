# Roadmap

[Documentation](../README.md) · [Development](README.md)

Planned input format support:

-  SVG (`.svg`)
-  Macintosh PICT (`.pict`, `.pct`)
-  more IFF formats
-  much more ;)

Planned features:

-  more target formats
-  Extend [retro metadata inspection](../metadata/reading.md#retro-graphics) beyond Amiga IFF to cover other platforms, including Atari hardware registers.
-  Extend EXIF orientation beyond JPEG previews to TIFF and import/export workflows.
-  Retro Aspect Ratio Preservation: Non-square pixel correction (e.g., C64 Multicolor 2:1 or Amiga PAL modes).
-  Integer Pixel-Art Scaling: Sharp Nearest-Neighbor upscaling (2x, 4x, 8x) without color bleeding.
-  Selectable Interpolation for Previews: Fast, optimized scaling for sharp previews in CLI or Wails.
