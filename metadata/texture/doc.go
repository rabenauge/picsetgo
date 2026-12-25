// Package texture inspects gaming and GPU texture headers without decoding
// pixels or depending on the pixel decoder registry.
//
// Set [Adapter.Format] to one read-only key per registration. The supported
// keys are "astc", "basis", "blp", "bntx", "bti", "gim", "gnf", "gvr", "pkm", "pvr",
// "tex0", "tim", "tim2", "tpl", "vtf" and "xvr". DDS and KTX have separate
// adapters in [github.com/rabenauge/picsetgo/metadata/dds] and
// [github.com/rabenauge/picsetgo/metadata/ktx].
//
// Use [BNTXAdapter] to inspect a specific Switch texture and [GNFAdapter]
// for a specific PS4 texture.
// The Texture group describes the first image, including dimensions, native
// format, compression, palette and sampler settings when known. A mipmap
// flag can be present without an exact level count. PowerVR v3 metadata
// blocks are available in Native. Reading headers does not validate texels.
//
// Sources implementing both [io.ReaderAt] and [io.Seeker] allow direct
// table access. Other streams can buffer up to 16 MiB of the input prefix.
// A table beyond that limit requires a seekable source.
package texture
