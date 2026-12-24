// Package iff registers Amiga IFF ILBM, PBM, ACBM, RGB8, RGBN, DEEP and
// ANIM decoders and ILBM and ANIM encoders with PicSetGo.
//
// Import the package for its registration side effects when using the
// PicSetGo codec registry.
//
//	import _ "github.com/rabenauge/picsetgo/formats/iff"
//
// # Decoding
//
// [Decode] reads a complete image and returns a *picsetgo.Image through
// the image.Image interface. [DecodeConfig] inspects dimensions and color
// model without decompressing pixels. For ANIM it uses the first bitmap.
// Supported layouts include indexed and 24-bit ILBM, contiguous ACBM
// bitplanes, 8-bit chunky PBM, HAM6, HAM8, Extra Half-Brite and ANIM-5,
// ANIM-7 and ANIM-8 vertical deltas. The decoders handle uncompressed
// data, ByteRun1 and Atari ST VDAT compression where applicable.
//
// RGB8 and RGBN expose genlock as transparency. DEEP reads the first
// RGB bitmap with up to 16 bits per component and optional alpha.
// It supports raw pixels, pixel RLE and 8-bit TVDC.
//
// Display features include mask planes, transparent colors, PCHG, SHAM and
// CTBL scanline palettes, and CRNG, CCRT and DRNG color cycling.
//
// # Inspecting the original container
//
// Use [github.com/rabenauge/picsetgo/metadata/iff] with the registry key
// "iff" to inspect the original file without decoding pixels. The metadata
// reader reports the particular FORM type in Variant. Metadata.Retro holds
// the initial display mode, stored palette, hotspot, color cycles, scanline
// changes and component byte ranges when available.
//
// The decoder may synthesize palette entries or render color cycles as
// frames. The metadata reader reports the stored CMAP entries and cycle
// declarations separately from ANIM frame timing. Use the metadata adapter
// to edit text, pixel aspect ratio or ANIM timing while preserving encoded
// image data.
//
// # Encoding
//
// [Encoder] writes indexed or 24-plane RGB ILBM. Use [picsetgo.ILBMEncodeOptions]
// to select a display profile, palette and compression. [EncodeIndexedContext]
// streams an indexed raster prepared with [github.com/rabenauge/picsetgo/formats/amigaplanar].
// [ANIMEncoder] writes indexed animations with ANIM-5 deltas and can preserve
// decoded HAM animations.
package iff
