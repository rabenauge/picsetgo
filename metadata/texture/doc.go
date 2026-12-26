// Package texture inspects gaming and GPU texture headers without decoding
// pixels or depending on the pixel decoder registry.
//
// Set [Adapter.Format] to one read-only key per registration. The supported
// keys are "astc", "basis", "bclim", "blp", "bntx", "bti", "ctpk", "gim", "gnf", "gvr", "gxt", "pkm", "pvr",
// "tex0", "tim", "tim2", "tpl", "vtf" and "xvr". DDS and KTX have separate
// adapters in [github.com/rabenauge/picsetgo/metadata/dds] and
// [github.com/rabenauge/picsetgo/metadata/ktx].
//
// Use [CTPKAdapter] for 3DS, [BNTXAdapter] for Switch, [GXTAdapter] for
// PlayStation Vita and [GNFAdapter] for PS4 texture selection.
// The Texture group describes the first image, including dimensions, native
// format, compression, palette and sampler settings when known. A mipmap
// flag can be present without an exact level count. PowerVR v3 metadata
// blocks are available in Native. Reading headers does not validate texels.
//
// Sources implementing both [io.ReaderAt] and [io.Seeker] allow direct
// table access. BCLIM reads the footer, scanning forward-only streams to EOF.
// Other streams can buffer up to 16 MiB of the input prefix.
// A table beyond that limit requires a seekable source.
package texture
