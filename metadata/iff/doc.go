// Package iff reads and losslessly edits metadata in EA IFF ILBM, ACBM,
// PBM, RGB8, RGBN, DEEP and ANIM files under the registry key "iff".
//
// RGFX and CD-i IMAG support metadata inspection only. [MayaAdapter]
// separately reads the four-byte-aligned Maya FOR4 CIMG container
// under "mayaiff". These readers do not decode or validate pixels.
//
// # Display and animation
//
// [Adapter] inspects chunks without decoding pixels. [metadata.RetroMetadata]
// describes the bitmap or the initial ANIM bitmap. For formats with BMHD,
// it reports geometry and masking. CAMG supplies the display mode, CMAP
// the stored palette and GRAB a signed hotspot. Check Technical for the
// color model, pixel aspect ratio and interlace.
//
// RGB8 and RGBN report three color channels of 8 or 4 bits each and a
// one-bit genlock channel. Technical.AlphaMode is "genlock".
//
// For DEEP, DGBL gives the display size, compression and pixel aspect.
// DLOC can override the bitmap dimensions. Technical.BitsPerChannel
// follows DPEL order. Element 17 indicates premultiplied alpha. The
// summary covers the first DBOD. Native retains subsequent declarations,
// including TVDC and DCHG, without interpreting them as ANIM frames.
//
// CRNG, CCRT and DRNG describe palette cycles. PCHG, SHAM and CTBL describe
// scanline changes. These declarations and the Deluxe Paint DPAN header are
// read-only. Use Animation for the observed frame count and ANHD timing.
// Missing or zero delays default to six ticks (100 ms). NativeComponents
// indexes declarations from later frames too. Offsets point to payloads
// relative to the outer FORM and exclude headers and padding. BODY, DBOD,
// ABIT and DLTA are indexed without copying their contents into Native.
//
// Check Warnings for malformed optional declarations retained in Native.
// The reader limits CMAP expansion to 65,536 entries and shares a budget of
// 1,048,576 records across scanline rows, register changes and DRNG cells.
//
// # Editing
//
// [RewritePalette] changes existing CMAP colors in ILBM, ACBM, PBM and
// ANIM. Use [PalettePatch] for a same-length palette or individual RGB
// registers. It preserves pixel indices and other native declarations.
//
// Global text refers to the outer FORM. Zero-based frame indices select
// direct ILBM FORM children of an ANIM. NAME, AUTH and (c) hold one title,
// author and copyright notice respectively, each up to 255 bytes. ANNO
// comments may repeat. Use printable ASCII and LF. TEXT remains native.
// In RGB8, RGBN and DEEP, normalized text omits trailing NUL bytes.
// Native retains the original payloads.
// [Adapter.Sanitize] can filter text in the outer FORM and direct frames.
//
// Pixel aspect ratio is global. It uses DGBL for DEEP and BMHD for other
// bitmaps or the first ANIM frame. Supply width:height with both values
// in 1..255. ANIM frame durations must fit positive whole ticks at 60 Hz.
// Timing edits also update absolute start times.
package iff
