// Package iff registers decoders for Amiga IFF ILBM, PBM, ACBM, and ANIM
// files.
//
// Import it for side effects when using picsetgo.Decode:
//
//	import _ "github.com/rabenauge/picsetgo/formats/iff"
//
// Currently supported: paletted and 24-bit truecolor ILBM, ACBM contiguous
// bitplanes, HAM6/HAM8, EHB, ANIM-5/7/8 vertical delta animations, 8-bit
// chunky PBM, uncompressed, ByteRun1, or Atari ST VDAT compression,
// mask-plane alpha, transparent-color alpha, PCHG, SHAM and CTBL scanline palettes,
// and CRNG/CCRT/DRNG color cycling.
// Encoders write indexed or 24-bit ILBM images and indexed ANIM animations.
package iff
