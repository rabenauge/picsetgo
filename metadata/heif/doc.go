// Package heif inspects and edits metadata for the primary image of AVIF,
// HEIC and HEIF containers without a pixel decoder.
//
// Register a separate [Adapter] for each key. The zero value handles "avif".
// Set Format to "heic" or "heif" for the other keys. The reader reports
// available sample depths, associated alpha, color profiles and HDR properties.
//
// The writer edits EXIF and XMP items describing the primary image.
// NewFieldStandard defaults to "XMP". Select "EXIF" for new fields with an
// EXIF mapping. ICC profiles can be assigned, replaced or removed without
// converting pixels. Rewriting and privacy cleanup require supported still
// images and reject sequences and indexed media. [Adapter.Sanitize] rebuilds
// the container from live items to avoid retaining old metadata packets.
package heif
