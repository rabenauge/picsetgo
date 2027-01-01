// Package picsetgo decodes, previews and converts images across modern,
// professional and historical graphics formats.
//
// Import the bundled codecs for their registration side effects.
//
//	import _ "github.com/rabenauge/picsetgo/formats/all"
//
// You can also import individual format packages to register just the codecs
// you need. Use [Decode] for a byte slice or [DecodeReader] for a stream.
// Use [Identify] to inspect a header, [DecodeWithLimits] to constrain a full
// raster and [DecodePreview] or [DecodePreviewBytes] for a fitted still.
// Small previews can sample DDS blocks, reconstruct a lower JPEG 2000
// resolution or stream lossless WebP rows. Source limits still apply.
// Common single-tile lossless 8-bit JPEG 2000 images can decode independent
// code-blocks in parallel, using at most four workers per image.
// Set [PreviewOptions.AutoOrient] to apply EXIF rotation and mirroring to
// JPEG, MPO, TIFF, PNG and WebP previews. Use [Image.AutoOrient] after
// decoding for exports.
// For complete metadata programs, see examples/inspect, examples/sidecar,
// examples/privacy and examples/koala in the repository.
// [Collection.SelectPreview] finds an embedded image by type and size.
// [Collection.DecodeEmbedded] verifies it under caller-supplied limits.
// Both full decoders return an [Image] with pixel data and, when available, metadata,
// animation frames and decoding warnings. [RegisteredFormatInfos] lists
// the decoders linked into your program.
//
// Use [Encode] to write an image to an [io.Writer]. The package includes PNG,
// APNG and GIF encoders by default. [RegisteredExportFormatInfos] lists the output
// formats available in your build and their capabilities.
// Use [DecodeAnimation] for all APNG frames. [Decode] reads the default
// PNG image and loads all frames for animated WebP. Use "apng" or "webp"
// with [Encode] to preserve playback, or "png" for a still.
// Both animation encoders can store changed rectangles. [DecodeAnimation]
// reconstructs each displayed canvas. GIF export selects a palette per frame
// and can crop opaque snapshots to their changed area.
// Import formats/webp to export still and animated WebP losslessly by default,
// or set webp.EncodeOptions.Quality from 1 to 100 for lossy color with alpha.
// Set webp.EncodeOptions.LowMemory for a streaming lossless search that
// can produce larger files. Use webp.EncodeOptions.Fast for a faster
// lossless search with potentially larger output. Select only one at quality zero.
// Import [github.com/rabenauge/picsetgo/formats/qoi] for lossless 8-bit
// RGB and RGBA still image export with the format key "qoi".
//
// [RegisteredCodecCapabilities] and [LookupCodecCapabilities] describe both
// input and output support. Use [github.com/rabenauge/picsetgo/capabilities]
// to include the adapters in your metadata registry.
//
// # Image collections
//
// Use [OpenCollection], [OpenCollectionReader] or [OpenCollectionBytes]
// to list entries without decoding the pixels. Close the collection after use.
// [Collection.Entries] returns the available pages, frames, layers, previews,
// gain maps, textures and mip levels. Pass an entry's Index to [Collection.Decode]
// or [Collection.Metadata]. For individual MPO views and pages in TIFF or BigTIFF,
// [Collection.DecodeOriented] applies the selected image's EXIF orientation.
//
// # Metadata
//
// [Image] carries decoder-specific information in Meta, Hardware and Warnings.
// Use [github.com/rabenauge/picsetgo/metadata] to inspect the original file,
// edit its metadata without re-encoding pixels or copy selected fields to
// another image. Use metadata.ExportJSON and metadata.ImportJSON to exchange
// normalized fields, and metadata.WalkFiles to visit a directory.
// The metadata registry is independent of the codec registry.
//
// Import [github.com/rabenauge/picsetgo/metadata/all] and call all.NewRegistry
// for file detection. The full registry has 70 format keys. Several variants
// can share one key, such as PSD and PSB under "psd". Use registry.Formats
// and registry.Capabilities to check the adapters included in your build.
//
//	registry, err := all.NewRegistry()
//	if err != nil {
//		return err
//	}
//	m, err := registry.ReadFile(ctx, "", "photo.jpg")
//	if err != nil {
//		return err
//	}
//	fmt.Println(m.Format, m.Width, m.Height, m.Technical)
//
// The result groups descriptive text, rights, camera settings, GPS coordinates
// and technical properties. Optional groups include Color and HDR for color
// declarations, sample types and Ultra HDR gain maps, MPF for indexed MPO
// views, Animation for frame timing, Texture for GPU layouts and Retro for
// historical graphics. Check these pointers before use. Native blocks can
// contain personal information.
//
// Use RewriteFile for a separate output, UpdateFile for an in-place edit,
// MapToFormat for a copy plan and SanitizeFile for privacy cleanup. Profile
// assignment with SetICCProfileFile changes the color declaration and leaves
// pixel values intact. Check CanWriteICC separately from field editing.
// [github.com/rabenauge/picsetgo/metadata/decoded] can snapshot a decoded
// image or apply a metadata policy during conversion.
//
// In the CLI, -metadata shows a summary and -metadata-json includes the
// native blocks. Use -metadata-capabilities all to inspect the build.
//
// # Standard and modern graphics
//
//   - JPEG, including Ultra HDR JPEG with a gain map
//   - JPEG-LS (lossless and near-lossless grayscale and RGB, 2–16 bits)
//   - Multi-Picture Object (MPO) stereo pairs and other indexed JPEG views
//   - PNG, GIF, BMP, TIFF (including BigTIFF import), WebP
//   - AVIF, HEIC/HEIF (with libheif), JPEG 2000 (JP2 and J2K), JPEG XL, JPEG XR
//   - TGA, PCX, DCX, QOI, Farbfeld
//   - NetPBM (PBM, PGM, PPM, PAM, PFM, PHM)
//
// # Professional graphics and HDR
//
//   - Adobe Photoshop PSD and PSB
//   - Encapsulated PostScript (EPS) with a TIFF or EPSI preview
//   - Krita KRA
//   - OpenRaster ORA
//   - FITS images, cube planes, gzip streams and Rice or GZIP tiles
//   - PixInsight XISF images with native samples and observation properties
//   - SER astronomy video frames, mosaics and timestamps
//   - OpenEXR
//   - Radiance HDR (RGBE and XYZE)
//   - Scitex CT (8-bit grayscale, RGB and CMYK)
//   - Pixar Raster (PXR), including tiled, run-length and 12-bit fixed-point images
//   - Softimage PIC
//   - SGI RGB
//   - Sun Raster
//
// # Camera RAW embedded previews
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
//   - Hasselblad 3FR with an explicit "3fr" family hint
//
// # Gaming and console textures
//
//   - DirectDraw Surface (DDS), including RGBA8 and BC1–BC7 export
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
//   - PlayStation Vita GXT v3, including P4 and P8 palettes, textures and mip levels
//   - PlayStation 4 GNF v2, including RGBA8 and BC1–BC7 import and export
//   - Nintendo 3DS BCLIM and CTPK, including texture and mip level selection in CTPK
//   - Wii U GTX and BFLIM, Switch XTX and GameCube/Wii TXTR from Retro Studios
//   - Nintendo Switch BNTX, including RGBA8 export with optional mipmaps
//   - GameCube and Wii BTI and TPL
//   - Wii TEX0
//   - Sega GVR and XVR
//
// # Texture compression
//
//   - DXT1 through DXT5
//   - BC1 through BC7, including BC6H HDR
//   - PVRTC1 and PVRTC2
//   - ETC1, ETC1A4, ETC2, EAC and ASTC 2D LDR
//   - ETC1S and UASTC LDR 4×4 in single 2D textures (.basis and .ktx2), including mipmaps
//   - Nintendo GX texture formats, including CMPR
//   - LATC and 3Dc
//
// # Retro computer graphics
//
//   - Amiga IFF ILBM, ACBM, PBM, RGB8, RGBN, DEEP and ANIM
//   - Amiga HAM6, HAM8 and Extra Half-Brite
//   - Amiga palette animations
//   - Atari ST DEGAS and DEGAS Elite
//   - Atari ST NEOchrome
//   - Atari 8-bit Graphics 0
//   - Macintosh MacPaint, including MacBinary PNTG files
//   - GEM IMG
//   - Commodore 64 Art Studio, Doodle and KoalaPainter
//   - ZX Spectrum SCR
//
// # Icons and cursors
//
//   - Windows ICO
//   - Windows CUR
//   - Windows animated cursors (ANI)
//   - Apple ICNS
//   - Amiga Workbench icons
//   - Amiga NewIcons and GlowIcons
//   - AmigaOS 4 ARGB and PNG icons
//
// # Terminal and window system graphics
//
//   - DEC Sixel
//   - X11 XBM and XPM
//   - X11 Window Dump (XWD)
//   - Wireless Bitmap (WBMP)
//
// # Native graphics APIs
//
// Use formats/amigaraw and formats/c64raw for headerless data with a known
// layout. The formats/amigaplanar and formats/c64bitmap packages prepare
// native rasters for export. The formats/atari8 and formats/atarist packages
// provide explicit operations for Atari graphics outside the decoder registry.
// Use [DecodeWithPalette] for a texture with a separate palette.
//
// # Standard Image Integration
//
// A *[Image] implements [image.Image], so you can pass a decoded image
// directly to functions that accept the standard library interface.
//
// Import formats/stdimage to register additional decoders for [image.Decode]
// and [image.DecodeConfig].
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
//   - Image conversion and export, including multi-size PNG-based ICO
//   - Embedded thumbnail extraction
//   - Camera RAW preview extraction
//   - Metadata inspection, lossless editing, copying and privacy cleanup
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
// installation with an HEVC decoder. The HEIF metadata adapter can inspect
// and edit supported still-image containers in a pure Go build.
//
// # Limitations
//
// EPS import uses the embedded preview at its stored resolution. The
// decoder never runs PostScript. Use [github.com/rabenauge/picsetgo/formats/eps.ErrNoPreview]
// to identify a missing or unsupported preview.
//
// Camera RAW pixel decoding uses embedded, camera-rendered previews. The
// read-only metadata adapter can inspect capture and sensor information
// even when a recognized file has no usable preview. Sensor development
// is outside the scope of the decoder.
//
// Photoshop import reads the saved composite image and embedded thumbnails.
// A document needs a saved composite for full-resolution decoding.
//
// Ultra HDR JPEG uses the "jpeg" key. Its gain map is a separate collection
// entry. JPEG export saves the base image without the gain map. MPO import
// uses the "mpo" key and exposes each view as a page. Export individual
// views to another format.
//
// FITS export writes one grayscale or planar RGB image. By default it
// retains FITS and XISF sample precision. For explicit integer or float
// storage use [github.com/rabenauge/picsetgo/formats/fits.EncodeOptions].
// [github.com/rabenauge/picsetgo/formats/xisf.DecodeImage] selects one image.
// [github.com/rabenauge/picsetgo/formats/ser.DecodeFrame] selects one frame.
//
// TGA export writes 24-bit BGR or 32-bit BGRA with straight alpha.
// Enable RLE with [github.com/rabenauge/picsetgo/formats/tga.EncodeOptions].
// DDS export writes one DX10 texture in RGBA8 by default. Use
// [github.com/rabenauge/picsetgo/formats/dds.EncodeOptions] to select BC1–BC7,
// request mip levels or declare linear input. BC6H supports signed HDR RGB.
//
// GNF export writes one tiled texture. Use
// [github.com/rabenauge/picsetgo/formats/gnf.EncodeOptions] to request
// mipmaps, choose BC compression or declare linear input. The default is
// uncompressed RGBA8. BC6H export reads native linear HDR samples.
//
// BNTX export writes one uncompressed RGBA8 texture. Use
// [github.com/rabenauge/picsetgo/formats/bntx.EncodeOptions] to set its name,
// sRGB declaration and number of additional mip levels. ASTC and BC blocks
// are decoded on import. BC6H export to BNTX uses the tone-mapped preview.
//
// Individual codecs may support different format variants,
// compression methods, metadata and export capabilities.
//
// # Project
//
// See https://github.com/rabenauge/picsetgo for source code, examples and issues.
package picsetgo
