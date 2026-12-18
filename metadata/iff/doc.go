// Package iff reads and losslessly edits metadata in EA IFF ILBM, ACBM,
// PBM and ANIM files under the registry key "iff".
//
// # Display and animation
//
// [Adapter] inspects chunks without decoding pixels. [metadata.RetroMetadata]
// describes the bitmap or the initial ANIM bitmap. BMHD supplies geometry
// and masking, CAMG the display mode, CMAP the stored palette and GRAB a
// signed hotspot. Check Technical for the color model, pixel aspect ratio
// and interlace. Unknown display properties remain unset.
//
// CRNG, CCRT and DRNG describe palette cycles. PCHG, SHAM and CTBL describe
// scanline changes. These declarations and the Deluxe Paint DPAN header are
// read-only. Use Animation for the observed frame count and ANHD timing.
// Missing or zero delays default to six ticks (100 ms). NativeComponents
// indexes declarations from later frames too. Offsets point to payloads
// relative to the outer FORM and exclude headers and padding. BODY, ABIT and
// DLTA are indexed without copying their contents into Native.
//
// Check Warnings for malformed optional declarations retained in Native.
// The reader limits CMAP expansion to 65,536 entries and shares a budget of
// 1,048,576 records across scanline rows, register changes and DRNG cells.
//
// # Editing
//
// Global text refers to the outer FORM. Zero-based frame indices select
// direct ILBM FORM children of an ANIM. NAME, AUTH and (c) hold one title,
// author and copyright notice respectively, each up to 255 bytes. ANNO
// comments may repeat. Use printable ASCII and LF. TEXT remains native.
// [Adapter.Sanitize] can filter text in the outer FORM and direct frames.
//
// Pixel aspect ratio is global. Changing it requires a BMHD directly in
// the bitmap FORM or first ANIM frame. Supply width:height with both values
// in 1..255. ANIM frame durations must fit positive whole ticks at 60 Hz.
// Timing edits also update absolute start times.
package iff
