# Choosing an output format

[PicSetGo](../README.md) · [Documentation](README.md)

PNG, APNG and GIF are registered automatically. Import `formats/all` or the individual
format packages to register the other encoders. Run `picsetgo -export-formats-json`
to list registered exports and their capabilities.

Additional native Go APIs write [Atari ST/STE DEGAS and NEOchrome](formats/retro/atari.md#native-atari-stste-degas-export),
Atari 8-bit formats, ZX Spectrum SCR, NetPBM/PFM samples and C64/Amiga/Atari RAW
graphics. See [native export and context APIs](exports.md) for their
formats, constraints and usage.

## Match the output to the source

| Goal | Start with |
| --- | --- |
| Keep 16-bit samples and alpha | [PNG](formats/png.md) or [TIFF](formats/tiff.md) |
| Save linear floating-point HDR samples | [OpenEXR](formats/openexr.md#writing) |
| Retain editable raster layers | [OpenRaster](formats/openraster.md) |
| Keep animation playback | [APNG](formats/png.md), [animated WebP](formats/webp.md), [GIF](formats/gif.md) or [Amiga ANIM](formats/retro/amiga.md#amiga-anim-export) for compatible indexed frames |
| Write a truecolor image with optional RLE | [TGA](formats/tga.md#export) |
| Compress a texture as BC1–BC7 | [DDS](formats/textures/dds.md#export) or [PS4 GNF](formats/textures/gnf.md#export) |
| Write an RGBA8 texture with mipmaps | [DDS](formats/textures/dds.md#export), [PS4 GNF](formats/textures/gnf.md#export), [Nintendo Switch BNTX](formats/textures/bntx.md#export-a-texture) or [KTX2](formats/textures/ktx2.md) |
| Set photographic compression quality | [JPEG](formats/jpeg.md#writing), [WebP](formats/webp.md#writing) or [AVIF](formats/avif.md) (quality settings in Go) |

Use [pixel loss reports](pixel-reports.md) to compare the actual export with the source or require identical pixels.

Use `-metadata-policy preserve` to transfer compatible fields during conversion.
Check the warnings for fields, profiles or animation details that the encoder could not retain.

## Further native context APIs

Use the format packages directly for C64 graphics memory and bitmap
conversion (`formats/c64raw`, `formats/c64bitmap`), Atari 8-bit ANTIC/GTIA
(`formats/atari8`), ZX Spectrum SCR (`formats/zxspectrum`) and precision-preserving
NetPBM/PFM samples (`formats/netpbm`). Depending on the format, these APIs
expose native components, profiles, analysis and conversion without adding automatic RAW detection or
new generic CLI exporters. Existing registered decoders keep their behavior.

See [native export and context APIs](exports.md) for options, ownership and
limitations, and [native API tests](testing.md#native-handoff-apis) for
commands and real reference files.

## Where to start

- [Compare registered encoders](formats/README.md)
- [Write to a Go stream](go.md#shared-export-api)
- [Choose a metadata transfer policy](metadata/transfer.md)
- [Control playback and frame timing](metadata/animation.md)
- [Export one entry or a ZIP archive](collections.md)
- [Set browser export options](wasm.md#export-settings)
