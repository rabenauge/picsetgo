// Package jpeg reads and edits JPEG metadata under the registry key "jpeg".
//
// [Adapter] reports image properties from the headers and copies compressed
// scans verbatim, including progressive scans. For shared descriptive,
// camera, GPS and rights fields, reads prefer standard XMP, then IPTC/IIM,
// then EXIF. COM takes precedence over XMP and EXIF UserComment for comments.
//
// Edits update recognized copies and must fit each native encoding and
// segment size. New fields default to XMP and new comments to COM.
// NewFieldStandard can select "XMP", "EXIF" or "IPTC". Opaque or extended
// XMP can prevent synchronization. A complete resolution edit also updates
// an existing JFIF density declaration.
//
// Ultra HDR edits target the base image. Cleanup processes both JPEGs and
// retains rendering parameters. The writer updates MPF offsets and XMP
// lengths when necessary. Use the metadata/mpo adapter for indexed views.
//
// ICC profiles can be read, assigned, replaced or removed. [Adapter.Sanitize]
// examines matching markers even between progressive scans.
package jpeg
