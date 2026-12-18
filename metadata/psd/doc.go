// Package psd reads and edits document-level Photoshop image resources
// under the registry key "psd" for both PSD and PSB files.
//
// [Adapter] reports image properties and resolution when available. It
// prefers XMP on reads and updates existing XMP, EXIF and IPTC/IIM copies
// of an edited field. NewFieldStandard selects "XMP" by default or "IPTC"
// for supported new fields. Copyright and software are read-only fields.
// ICC profiles can be assigned, replaced or removed.
//
// Resource edits and [Adapter.Sanitize] preserve the layer data and saved
// composite. Cleanup applies to document resources. Layer names and content
// can still contain personal information.
package psd
