// Package openexr inspects OpenEXR headers under the registry key "openexr".
//
// [Adapter] selects one part with Part, starting at zero. PageIndex and
// PageCount report the selection and total number of parts. The reader
// reports channels, compression, sample type and available chromaticities.
// Document lists part names and gives the selected part's display window
// dimensions and print resolution. Previews describes embedded previews
// and lower tile levels without reading the chunk tables.
//
// Use Set or Remove to edit the comments and [Owner] attributes of the
// selected part. [Adapter.Sanitize] covers all parts. Rewrites adjust chunk
// offsets for header size changes and preserve the encoded pixel chunks.
package openexr
