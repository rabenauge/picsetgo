// Package png reads and edits PNG and APNG metadata under the registry
// key "png".
//
// [Adapter] reports sample depth, color type, transparency, interlacing
// and available color and HDR declarations. APNG supports frame duration
// and loop count changes. Edits preserve compressed IDAT and fdAT data.
//
// # Text and native packets
//
// Each mapped, unlocalized text chunk supplies one value. New text uses
// uncompressed UTF-8 iTXt. Localized text and unmapped keywords remain
// available as native blocks. For shared fields, unlocalized PNG text
// takes priority, followed by XMP in iTXt and EXIF in eXIf. Edits update
// recognized copies and store new extended fields such as rating, capture
// settings and GPS in XMP. LicenseURL is a single rights statement mirrored
// in unlocalized PNG text and XMP. [Adapter.Sanitize] also examines localized
// and compressed text.
//
// # Image declarations
//
// The pHYs chunk stores either a pixel aspect ratio or a density in pixels
// per meter. Gamma edits change gAMA. Assigning an ICC profile writes iCCP
// and requires an image without an explicit sRGB or cICP declaration.
// Profile assignment and removal leave image samples unchanged.
package png
