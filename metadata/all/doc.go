// Package all builds a metadata registry with content detection.
//
// Call [NewRegistry] to get an independent registry. An empty format key on
// a file operation requests [Detect]. Stream operations take an explicit
// key. Use "tga" for legacy TGA files without a footer. The detector checks
// signatures and selected headers. The adapter validates the container.
//
// # Format keys
//
// The full registry supports both field edits and privacy cleanup for
// avif, gif, heic, heif, iff, jp2, jpeg, jpegxl, jpegxr, ktx1, ktx2,
// openexr, png, psd, radiance, tga, tiff and webp.
//
// ICC profile editing is available for avif, heic, heif, jpeg, jpegxr,
// png, psd, tiff and webp.
//
// The ani, dcx, dds and fits adapters support field edits without privacy cleanup.
// JPEG-LS (jpegls), Scitex CT (sct),
// Pixar Raster (pxr), SER (ser), XISF (xisf), MPO (mpo), Camera RAW (cameraraw), raw JPEG 2000 codestreams (j2k), NetPBM (netpbm)
// and the texture keys astc, basis, bclim, bflim, blp, bntx, bti, ctpk, gim, gnf, gtx, gvr, gxt, pkm, pvr, tex0, tim,
// tim2, tpl, txtr, vtf, xtx and xvr are read-only. The screen adapters artstudio, atari8-scr,
// degas, doodle, koala, macpaint, neochrome and zxspectrum-scr also read only.
// Some raw screen layouts are recognizable by length alone.
//
// Selective builds may include fewer adapters. Call the registry's Formats
// and Capabilities methods to check your build. CanWrite means at least one
// field supports Set. Check the individual field operations and CanWriteICC
// before editing. File-specific restrictions still apply.
//
// # Choosing an individual adapter
//
// Most keys match the package name. For a smaller registry, register the
// zero-value Adapter from the corresponding package. The following packages
// handle multiple keys.
//
//   - [github.com/rabenauge/picsetgo/metadata/heif] defaults to avif.
//     Set Format for heic or heif.
//   - [github.com/rabenauge/picsetgo/metadata/jpeg2000] provides Adapter
//     for jp2 and CodestreamAdapter for j2k.
//   - [github.com/rabenauge/picsetgo/metadata/ktx] defaults to ktx1.
//     Set Version to Version2 for ktx2.
//   - [github.com/rabenauge/picsetgo/metadata/retro] requires Format
//     for each of the read-only screen keys.
//   - [github.com/rabenauge/picsetgo/metadata/texture] requires Format
//     for each of the read-only texture keys. Use BNTXAdapter, CTPKAdapter, GTXAdapter, XTXAdapter, GXTAdapter or GNFAdapter for texture selection.
package all
