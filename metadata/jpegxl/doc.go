// Package jpegxl reads and edits JPEG XL metadata under the registry key
// "jpegxl".
//
// [Adapter] handles bare codestreams and boxed files. The reader reports
// sample type, orientation and color information when available. Embedded
// ICC profiles are read-only.
//
// Adding EXIF or XMP to a bare codestream wraps it in a JPEG XL container.
// New fields use XMP by default. Set NewFieldStandard to "EXIF" for supported
// new fields. [Adapter.Sanitize] examines EXIF and XMP boxes, including
// Brotli-compressed copies. The image codestream bytes remain unchanged.
package jpegxl
