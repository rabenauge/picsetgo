// Package jpeg reads and edits JPEG metadata under the registry key "jpeg".
//
// [Adapter] reports image properties from the headers and copies compressed
// scans verbatim, including progressive scans. For shared descriptive,
// camera, GPS and rights fields, reads prefer standard XMP, then IPTC/IIM,
// then EXIF. COM takes precedence over XMP and EXIF UserComment for comments.
//
// Edits update recognized copies and must fit each native encoding and
// segment size. New fields default to XMP and new comments to COM.
// NewFieldStandard can select "XMP", "EXIF" or "IPTC". The writer rejects
// multi-picture files and can reject edits when opaque or extended XMP
// prevents synchronization. A complete resolution edit also updates an
// existing JFIF density declaration.
//
// ICC profiles can be read, assigned, replaced or removed. [Adapter.Sanitize]
// examines matching markers even between progressive scans.
package jpeg
