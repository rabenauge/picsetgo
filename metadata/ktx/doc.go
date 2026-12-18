// Package ktx inspects texture layouts and rewrites key/value metadata
// without decoding mipmap levels.
//
// Register the zero-value [Adapter] for "ktx1" and a second adapter with
// Version set to [Version2] for "ktx2". Both versions support [Orientation].
// KTX2 also supports [Swizzle] and the software field. The reader reports
// text values in Texture.KeyValueMetadata and original value bytes in Native.
//
// Use [Adapter.WithTextKeys] to register vendor text keys before adding the
// adapter to a registry. Refer to those fields with [Key]. For binary vendor
// values, use [Adapter.RewriteKeys] with [KeyChange]. The KTX namespace is
// reserved. [Adapter.Sanitize] filters matching keys, including duplicates,
// while retaining orientation and swizzle.
package ktx
