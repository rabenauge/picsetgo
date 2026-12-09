// Package picsetgo decodes, previews and converts images across modern,
// professional and historical graphics formats.
//
// To register the bundled decoders and encoders, add this import to your program:
//
//	import _ "github.com/rabenauge/picsetgo/formats/all"
//
// You can also import individual format packages to register just the codecs
// you need. Use [Decode] for a byte slice or [DecodeReader] for a stream.
// Both return an [Image] with pixel data and, when available, metadata,
// animation frames and decoding warnings.
//
// Use [Encode] to write an image to an [io.Writer]. The package includes PNG
// and GIF encoders by default. [RegisteredExportFormatInfos] lists the output
// formats available in your build and their capabilities.
// Import formats/webp to export static WebP images losslessly by default,
// or set webp.EncodeOptions.Quality from 1 to 100 for lossy color with alpha.
//
// # Supported Input Formats
//
// Standard and modern graphics:
//
//   - JPEG, PNG, GIF, BMP, TIFF, WebP
//   - AVIF, HEIC/HEIF, JPEG 2000, JPEG XL, JPEG XR
//   - TGA, PCX, QOI, Farbfeld
//   - NetPBM (PBM, PGM, PPM, PAM, PFM)
//
// Professional graphics and HDR:
//
//   - Adobe Photoshop PSD and PSB
//   - Krita KRA
//   - OpenRaster ORA
//   - OpenEXR
//   - Radiance HDR (RGBE and XYZE)
//   - Softimage PIC
//   - SGI RGB
//   - Sun Raster
//
// Camera RAW embedded previews:
//
//   - Adobe DNG
//   - Canon CR2 and CR3
//   - Nikon NEF and NRW
//   - Sony ARW, SR2 and SRF
//   - Fujifilm RAF
//   - Olympus ORF
//   - Panasonic RW2
//   - Pentax PEF
//   - Samsung SRW
//   - Leica RWL
//   - Epson ERF
//   - Phase One IIQ
//   - Mamiya MEF
//   - Hasselblad 3FR
//
// Gaming and console textures:
//
//   - DirectDraw Surface (DDS)
//   - Khronos KTX1 and KTX2
//   - Basis Universal (.basis)
//   - Standalone PKM 1.0 and 2.0 (.pkm) and ASTC (.astc)
//   - Valve VTF
//   - Blizzard BLP1 and BLP2
//   - PlayStation TIM
//   - PlayStation 2 TIM2
//   - Sony GIM
//   - Dreamcast PVR
//   - PowerVR PVR v2 and v3
//   - GameCube and Wii BTI and TPL
//   - Wii TEX0
//   - Sega GVR and XVR
//
// Texture compression:
//
//   - DXT1 through DXT5
//   - BC1 through BC7, including BC6H HDR
//   - PVRTC1 and PVRTC2
//   - ETC1, ETC2, EAC and ASTC 2D LDR
//   - ETC1S and UASTC LDR 4×4 in single 2D textures (.basis and .ktx2), including mipmaps
//   - Nintendo GX texture formats, including CMPR
//   - LATC and 3Dc
//
// Retro computer graphics:
//
//   - Amiga IFF ILBM, ACBM, PBM and ANIM
//   - Amiga HAM6, HAM8 and Extra Half-Brite
//   - Amiga palette animations
//   - Atari ST DEGAS and DEGAS Elite
//   - Atari ST NEOchrome
//   - Atari 8-bit Graphics 0
//   - GEM IMG
//   - Commodore 64 Art Studio, Doodle and KoalaPainter
//   - ZX Spectrum SCR
//
// Icons and cursors:
//
//   - Windows ICO import and multi-size PNG-based export
//   - Windows CUR
//   - Windows animated cursors (ANI)
//   - Apple ICNS
//   - Amiga Workbench icons
//   - Amiga NewIcons and GlowIcons
//   - AmigaOS 4 ARGB and PNG icons
//
// Terminal and window system graphics:
//
//   - DEC Sixel
//   - X11 XBM and XPM
//   - X11 Window Dump (XWD)
//   - Wireless Bitmap (WBMP)
//
// # Standard Image Integration
//
// A *[Image] implements [image.Image], so you can pass a decoded image
// directly to functions that accept the standard library interface.
//
// To register additional decoders for [image.Decode] and [image.DecodeConfig],
// add this import:
//
//	import _ "github.com/rabenauge/picsetgo/formats/stdimage"
//
// Formats without reliable or unique signatures remain
// available through the picsetgo decoder registry or
// format-specific decoding functions.
//
// # Features
//
//   - Content-based image format detection
//   - Decoder and encoder registries
//   - Standard Go image.Image compatibility
//   - Image conversion and export
//   - Embedded thumbnail extraction
//   - Camera RAW preview extraction
//   - Metadata inspection
//   - Animation decoding and export
//   - Native HDR floating-point image data
//   - 16-bit channel precision
//   - Texture mipmap selection
//   - Transparency and palette preservation
//   - Resource limits and malformed input validation
//   - Selective codec builds
//   - Command-line interface
//   - WebAssembly browser conversion
//   - Wails integration
//
// # Platform Support
//
// The default build uses pure Go and supports
// Linux, FreeBSD, macOS, Windows and WebAssembly.
//
// HEIC decoding requires cgo, the libheif build tag and a native libheif
// installation with an HEVC decoder.
//
// # Limitations
//
// Camera RAW support is limited to extracting embedded, camera-rendered images.
//
// Photoshop import reads the saved composite image and embedded thumbnails.
// A document needs a saved composite for full-resolution decoding.
//
// Individual codecs may support different format variants,
// compression methods, metadata and export capabilities.
//
// # Project
//
// Source code, documentation, examples and issue tracking:
//
// https://github.com/rabenauge/picsetgo
package picsetgo
