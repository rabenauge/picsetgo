// Package decoded connects PicSetGo images to the metadata registry.
//
// [FromImage] snapshots information retained by a decoder, including warnings,
// decoder fields and hardware details. A decoder may discard native blocks
// or combine repeated values. For IFF component ranges, palette declarations
// and other original metadata, read the source container with the registry.
//
// [EncodeBytes] encodes pixels once, then applies the selected fields to the
// encoded output. Set [EncodeOptions.Source] to the original metadata and
// choose an explicit transfer policy. Only [metadata.PolicyNone] allows a
// nil source. Preserve, technical and unrestricted strict conversions
// also copy compatible ICC profiles without transforming colors. Supply
// pixels in the source color space. Inspect the returned transfer plan
// for skipped fields, including [metadata.ICCProfile]. Warnings describe
// playback changes and omitted previews separately from strict failures.
//
// The destination needs a registered pixel encoder and, for metadata edits,
// a matching metadata adapter. Importing decoded registers no extra codecs.
package decoded
