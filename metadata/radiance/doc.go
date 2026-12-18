// Package radiance inspects Radiance RGBE and XYZE files under the registry
// key "radiance".
//
// [Adapter] reports shared-exponent samples and linear transfer. The reader
// collects exposure, color correction, chromaticities and tone mapping when
// available. Original header records remain accessible in Native.
//
// Only explicit ASCII comments support ordinary edits. Comments may repeat.
// Use [Adapter.Sanitize] to filter comments or command history. Header
// changes preserve the encoded raster.
package radiance
