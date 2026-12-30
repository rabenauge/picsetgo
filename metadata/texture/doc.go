// Package texture inspects gaming and GPU texture headers without decoding
// pixels or depending on the pixel decoder registry.
//
// Set [Adapter.Format] to one read-only key per registration. The supported
// keys are "astc", "basis", "bclim", "bflim", "blp", "bntx", "bti", "ctpk", "gim", "gnf", "gtx", "gvr", "gxt", "pkm", "pvr",
// "tex0", "tim", "tim2", "tpl", "txtr", "vtf", "xtx" and "xvr". DDS and KTX have separate
// adapters in [github.com/rabenauge/picsetgo/metadata/dds] and
// [github.com/rabenauge/picsetgo/metadata/ktx].
//
// Use [CTPKAdapter] for 3DS, [GTXAdapter] for Wii U,
// [BNTXAdapter] or [XTXAdapter] for Switch, [GXTAdapter] for
// PlayStation Vita and [GNFAdapter] for PS4 texture selection.
// The Texture group describes the first image, including dimensions, native
// format, compression, palette and sampler settings when known. A mipmap
// flag can be present without an exact level count. PowerVR v3 metadata
// blocks are available in Native. Reading headers does not validate texels.
//
// Use [ReadPVRBlocks] and [RewritePVRBlocks] for native PowerVR v3
// FourCC/key pairs. These operations are independent of registry text
// patches. Rewrites check the size of the mip chain without decoding it.
// The older PowerVR v2 and Dreamcast variants remain read-only.
//
// Sources implementing both [io.ReaderAt] and [io.Seeker] allow direct
// table access. BCLIM and BFLIM read the footer, scanning forward-only streams to EOF.
// GTX and XTX scan the block sequence. Other streams can buffer up to 16 MiB of the input prefix.
// A table beyond that limit requires a seekable source.
package texture
