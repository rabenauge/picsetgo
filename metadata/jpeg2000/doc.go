// Package jpeg2000 inspects JP2 containers and raw JPEG 2000 codestreams
// without decoding samples.
//
// [Adapter] uses "jp2" for JP2 containers. It edits XMP and EXIF fields,
// exposes native ICC and IPTC data and preserves the codestream. New fields
// use XMP by default. Set NewFieldStandard to "EXIF" for supported new fields.
// [Adapter.Sanitize] filters metadata while preserving the image header and
// codestream boxes. ICC profile replacement is unavailable.
//
// [CodestreamAdapter] uses the read-only key "j2k". It reads dimensions,
// tile geometry and component precision from SIZ and leaves the stream at
// the following marker.
package jpeg2000
