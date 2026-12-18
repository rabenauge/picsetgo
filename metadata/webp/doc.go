// Package webp reads and edits metadata in still and animated WebP
// containers under the registry key "webp".
//
// [Adapter] inspects VP8 and VP8L image properties, transparency, ICC
// profiles and playback metadata. For animations, set frame durations in
// whole milliseconds and loop counts in complete plays. A loop count of
// zero requests infinite playback.
//
// EXIF and XMP fields are global. Edits update existing copies and default
// to XMP for new fields. Set NewFieldStandard to "EXIF" for new fields
// representable in EXIF. ICC profiles can be assigned, replaced or removed.
// [Adapter.Sanitize] checks all top-level EXIF and XMP copies, including
// shadowed ones. Edits preserve encoded image and alpha data.
package webp
