// Package tga reads and edits Truevision TGA metadata under the registry
// key "tga". Specify this key explicitly for legacy files without a footer.
//
// [Adapter] can add a TGA 2.0 Extension Area for author, comments, software,
// software version, pixel aspect ratio and gamma. The author and software
// ID each allow up to 40 printable ASCII characters. Comments allow four
// lines of up to 80 characters each. Use N.NN and an optional letter for
// the software version.
//
// Ordinary edits retain the offsets of the raster, palette entries and
// private developer data. [Adapter.Sanitize] clears entire fixed-width
// records, including bytes after the first NUL.
package tga
