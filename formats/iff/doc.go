// Package iff registers Amiga IFF ILBM, PBM, ACBM and ANIM decoders and
// ILBM and ANIM encoders with PicSetGo.
//
// Import the package for its registration side effects when using the
// PicSetGo codec registry.
//
//	import _ "github.com/rabenauge/picsetgo/formats/iff"
//
// # Decoding
//
// [Decode] reads an image and [DecodeConfig] inspects its configuration.
// Supported layouts include indexed and 24-bit ILBM, contiguous ACBM
// bitplanes, 8-bit chunky PBM, HAM6, HAM8, Extra Half-Brite and ANIM-5,
// ANIM-7 and ANIM-8 vertical deltas. The decoders handle uncompressed
// data, ByteRun1 and Atari ST VDAT compression where applicable.
//
// Display features include mask planes, transparent colors, PCHG, SHAM and
// CTBL scanline palettes, and CRNG, CCRT and DRNG color cycling.
//
// # Encoding
//
// [Encoder] writes indexed or 24-plane RGB ILBM. Use picsetgo.ILBMEncodeOptions
// to select a display profile, palette and compression. [EncodeIndexedContext]
// streams an indexed raster prepared with [github.com/rabenauge/picsetgo/formats/amigaplanar].
// [ANIMEncoder] writes indexed animations with ANIM-5 deltas and can preserve
// decoded HAM animations.
//
// For text, frame metadata and pixel aspect ratio edits that preserve existing
// image data, use [github.com/rabenauge/picsetgo/metadata/iff] with the
// metadata registry key "iff".
package iff
