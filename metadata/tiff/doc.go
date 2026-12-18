// Package tiff inspects and edits TIFF and BigTIFF under the registry
// key "tiff".
//
// [Adapter] selects a zero-based main-chain page with Page. It reports page
// count, image properties, descriptive fields, camera and GPS tags and rights
// information. Reads prefer XMP over matching native tags. Edits update
// existing copies. NewFieldStandard defaults to "XMP". Select "TIFF" for
// new fields with native tags and observe their narrower encoding limits.
// ICC profile changes apply to the selected page.
//
// Ordinary edits can append a replacement image directory while preserving
// strips, tiles, other pages and private data at their original offsets.
// Old metadata bytes can remain in the file. Use [Adapter.Sanitize] for
// privacy cleanup across all pages. [SanitizeEXIF] handles a bare TIFF
// payload inside an EXIF packet.
package tiff
