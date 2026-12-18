// Package jpegxr reads and edits JPEG XR, Windows Media Photo and HD Photo
// metadata under the registry key "jpegxr".
//
// [Adapter] selects one main-chain page with Page, starting at zero.
// PageCount reports the number of pages. The reader reports sample type and
// color information for recognized pixel layouts. XMP takes precedence over
// native UTF-8 directory tags on reads.
//
// Edits update existing copies. Set NewFieldStandard to "JXR" to use native
// tags for supported new fields. ICC profile changes apply to the selected
// page. [Adapter.Sanitize] covers all pages. The encoded image and any
// separate alpha stream retain their original bytes.
package jpegxr
