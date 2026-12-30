# Metadata adapters

[Documentation](../README.md) · [Metadata](README.md)

## Supported fields and edits

| Registry key | Available metadata | Editing behavior |
|---|---|---|
| `artstudio`, `atari8-scr`, `degas`, `doodle`, `koala`, `macpaint`, `neochrome`, `zxspectrum-scr` | [Retro screen layouts, palettes and registers](reading.md#retro-graphics) | [Native patches](editing.md#native-colors-and-screen-attributes) for DEGAS, NEOchrome, C64 and ZX Spectrum. MacPaint and Atari 8-bit remain read-only. |
| `mayaiff` | Maya FOR4 CIMG tile header. | Read-only. |
| `iff` | [ILBM, ACBM, PBM, RGB8, RGBN, DEEP and ANIM](reading.md#iff-metadata). Text, image geometry, channel depths, display modes and native chunks. | [Edit text and pixel aspect ratio](editing.md#edit-iff-metadata) without re-encoding. ANIM also supports frame text and timing. [Native CMAP edits](editing.md#native-colors-and-screen-attributes) can change colors. RGFX and CD-i IMAG support inspection only. |
| `png` | `tEXt`, `zTXt` and `iTXt`. Title, author, description, comment, copyright, software and the custom `Keywords` and `LicenseURL` keywords. Photo fields use eXIf and XMP. | Each unlocalized chunk supplies one value. Shared fields prefer unlocalized PNG text, then XMP, then EXIF. Edits synchronize recognized copies. New text uses UTF-8 iTXt. Set or remove `pixelAspectRatio` or `pixelsPerMeter` in the same pHYs chunk. Localized iTXt, unknown chunks, IDAT and APNG frame data are preserved during normalized edits. [APNG timing and loop count](animation.md) are editable. |
| `jpeg` | Standard XMP, EXIF text and photo tags, Photoshop IPTC/IIM, COM and read-only [Ultra HDR gain map parameters](../formats/jpeg.md#ultra-hdr). | Verified Ultra HDR pairs support primary edits and cleanup of both JPEGs. Other multi-picture inputs need the MPO adapter. For ordinary JPEGs, reads prefer XMP, then IPTC, then EXIF. Edits update existing copies of the field. New descriptive fields default to XMP. Use `jpeg.Adapter{NewFieldStandard: "EXIF"}` or `"IPTC"` to select native storage for a new field. New comments use COM by default. Explicit `"EXIF"` or `"XMP"` selects UserComment. |
| `webp` | Global XMP and EXIF text and photo tags in still and animated WebP. ICC profiles are available in `Native`. | Edits update existing copies in both standards. New fields use XMP by default. Use `webp.Adapter{NewFieldStandard: "EXIF"}` for supported new EXIF fields. Simple VP8 and VP8L images gain a VP8X header when the first metadata chunk is added. Animated WebP supports [frame timing and loop edits](animation.md). |
| `tiff` | Per-page XMP, EXIF and native ImageDescription, Artist, Copyright and Software tags in classic TIFF and BigTIFF, in either byte order. | Reads prefer XMP. Edits update existing copies. New fields use XMP by default. Use `tiff.Adapter{NewFieldStandard: "TIFF"}` to create supported native tags. |
| `mpo` | [MPF image type and dependencies](../formats/mpo.md), EXIF, XMP, IPTC, comments and ICC per JPEG view. | Edit fields and ICC in one zero-based view with `Page`. No whole-file cleanup. |
| `dcx` | [PCX page headers](../formats/dcx.md), page index and count, pixel format and resolution. | Set or remove `dpi`, `xResolution` or `yResolution` on one page. The unit is inches. |
| `krita`, `openraster` | [Document, layer and preview headers](reading.md#documents-and-stored-previews), XML and available resolution. Krita also reads document information. | Read-only. |
| `psd` | Document-level XMP, EXIF photo tags and IPTC/IIM in PSD and PSB. Embedded ICC profiles are available in `Native`. | New fields use XMP by default. Use `psd.Adapter{NewFieldStandard: "IPTC"}` to create a supported IIM field. Edits synchronize existing XMP, EXIF and IIM copies. |
| `tga` | Author name, comments, software ID and version, gamma and pixel aspect ratio in the TGA 2.0 Extension Area. Image ID and extension bytes are available in `Native`. | Set or remove an author or software ID of up to 40 printable ASCII characters. Set, append or remove comments, up to four lines of 80 characters each. |
| `bmp` | DIB geometry, pixel layout, resolution and available color profiles. | Read-only. Linked profile paths are never opened. |
| `ico`, `cur`, `icns` | Icon entries, embedded representations and available cursor hotspots. | Read-only. Use `ForEntry` to inspect one image. |
| `amigaicon` | Workbench DiskObject, tool strings and icon data. | Set or remove `positionX` and `positionY`, set `stackSize`. PNG icons remain read-only. |
| `ani` | Windows RIFF ACON cursor steps, icon indices, hotspots and timing tables. | Edit the default or per-step rate while preserving embedded ICO and CUR images. |
| `gif` | Document-level comments in GIF87a and GIF89a. Each text comment supplies one value in file order. | Set, append or remove text comments. New text accepts printable ASCII, tab, CR and LF. Opaque comments remain in `Native` and survive text edits. The adapter also supports [pixel aspect ratio](../formats/gif.md), [frame timing and loop count](animation.md). |
| [`jpegls`](../formats/jpegls.md) | Comments, precision, channels, NEAR and lossless flag. | Read-only. |
| [`sct`](../formats/scitex.md) | Image name as title, color model, dimensions and native header. | Read-only. |
| [`pxr`](../formats/pxr.md) | Pixar Raster label as `description`, channel mask, bit depth, storage, tiles, alpha mode, canvas offsets and native header. | Read-only. |
| [`fits`](../formats/fits.md) | Selected HDU and primary headers, axes, scaling, object, instrument, exposure, authors and comments. | Set or remove title, authors, comments, camera model and exposure time. Append authors or comments. Requires an uncompressed image header without a checksum. |
| [`ser`](../formats/ser.md) | Camera, observer, telescope, color layout and frame timestamps. | Read-only. |
| [`xisf`](../formats/xisf.md) | XML, image and file properties, FITS keywords, channels and numeric storage. | Read-only. |
| `openexr` | Per-part comments, image owner and raw attributes in scanline, tiled, multipart and deep OpenEXR files. | Set or remove one UTF-8 string per field. Rewrites update chunk offsets and copy all pixel chunks verbatim. |
| `netpbm` | [NetPBM](../formats/netpbm.md) variant, channel layout, precision and header comments. PFM and PHM also provide HDR sample type, byte order and scale. | Read-only. |
| `radiance` | Comments, dimensions and raw header lines in Radiance RGBE and XYZE pictures. | Set, append or remove explicit `#` comment lines. Rewrites preserve technical declarations, command history and stored scanlines. |
| `cameraraw` | Capture information, stored previews and available EXIF, XMP, IPTC and ICC packets from supported Camera RAW families. | Read-only. |
| `astc`, `basis`, `pkm`, `pvr` | Block geometry, compression and declared color space. Includes 3D ASTC, Basis collections, PowerVR v2/v3 and Dreamcast PVRT. | Read-only through ordinary field edits. [Native PowerVR v3 blocks](textures.md) have a dedicated writer. |
| `vtf`, `blp` | Source texture flags, faces and frame counts, BLP encoding and populated mip levels. | Read-only. |
| `tim`, `tim2`, `gim` | PlayStation image formats and palettes, TIM video memory coordinates and picture counts. | Read-only. |
| [`gxt`](../formats/textures/gxt.md) | PlayStation Vita texture descriptors, P4 and P8 palette banks, channel order, compression and mipmaps. | Read-only. |
| [`gnf`](../formats/textures/gnf.md) | PS4 texture formats, channel selectors, cube faces, mipmaps, tile mode and pitch. | Read-only. |
| [`gtx`, `bflim`, `xtx`, `txtr`](../formats/textures/nintendo.md) | Nintendo texture layout, channel order, compression, mipmaps and TXTR palette details. | Read-only. |
| [`bclim`, `ctpk`](../formats/textures/3ds.md) | Nintendo 3DS pixel format, tiling, compression, BCLIM orientation and alignment, CTPK names and mipmaps. | Read-only. |
| [`bntx`](../formats/textures/bntx.md) | Nintendo Switch texture names, pixel formats, arrays, cube faces, mipmaps, channel selectors and layout flags. | Read-only. |
| `tpl`, `bti`, `tex0`, `gvr`, `xvr` | GameCube, Wii and Xbox formats, embedded palette details and available sampler settings. | Read-only. |
| `ktx1`, `ktx2` | Texture geometry, native format IDs, mipmaps and original key/value data, including texture formats outside the pixel decoders' coverage. | Set or remove orientation and configured vendor text fields. KTX2 also supports swizzle and writer identification. Use `RewriteKeys` for opaque vendor values. |
| `dds` | Legacy and DX10 texture headers with native format IDs, mipmaps, arrays, cubemap faces, volumes and alpha modes when declared. | Edit `alphaMode` in DX10 and standard DXT2–DXT5 files. Set `sRGB` on matching DXGI formats. |
| `avif`, `heic`, `heif` | The primary picture's XMP, EXIF text and photo tags, ICC profiles and coded dimensions. | Edit the primary picture's descriptive fields in still containers. New fields use XMP by default. Use `heif.Adapter{NewFieldStandard: "EXIF"}` to store supported new fields in EXIF. |
| `jpegxl` | Document-level XMP and EXIF text and photo tags, oriented dimensions and any embedded ICC profile. XML and JUMBF boxes are available in `Native`. | New fields use XMP by default. Use `jpegxl.Adapter{NewFieldStandard: "EXIF"}` for supported new EXIF fields. The first metadata edit on a raw codestream wraps it in a JPEG XL container. |
| `jp2` | XMP and EXIF from UUID boxes, plus ICC profiles, native IPTC, XML and other UUID payloads. | Edit document-level EXIF and XMP. New fields use XMP by default. Use `jpeg2000.Adapter{NewFieldStandard: "EXIF"}` for supported new EXIF fields. |
| `j2k` | Raw JPEG 2000 dimensions, component precisions, signedness and tile dimensions from the SIZ marker. | Read-only. |
| `jpegxr` | Per-image XMP and native UTF-8 fields in JPEG XR, Windows Media Photo and HD Photo. ICC, IPTC and original EXIF and GPS directory data are available in `Native`. | Set `Page` to select a zero-based directory. New fields use XMP by default. Use `jpegxr.Adapter{NewFieldStandard: "JXR"}` for supported new UTF-8 tags. |

## Shared XMP, EXIF and IPTC fields

JPEG, WebP, TIFF, Photoshop and HEIF XMP support Dublin Core title, description, rights, creator and subject,
plus XMP CreatorTool and exif:UserComment. Setting a language alternative edits `x-default` and
preserves translations. Removing the field removes its alternatives. EXIF
supports description, artist, copyright, software, UserComment and the [photo fields](fields.md#photo-and-rights-fields). IPTC supports object
name, by-line, caption, copyright and keywords. Native length and encoding
constraints apply to each edited copy. Extended XMP is available as raw data.
Descriptive edits involving Extended XMP and edits to multi-picture JPEGs
return an error. EXIF removal drops the tag reference. Old bytes can remain
in unreferenced TIFF space.

## Input limits and rewrites

The adapters buffer up to 512 MiB of input and validate container structure
for rewrites. PNG additionally verifies chunk CRCs and bounds decompressed
text. Pixel payloads pass through verbatim. See the [PNG specification](https://www.w3.org/TR/png-3/),
[XMP specifications](https://developer.adobe.com/xmp/docs/xmp-specifications/) and
[JPEG marker syntax](https://www.w3.org/Graphics/JPEG/itu-t81.pdf).

For container-specific details, follow the format links in the [capability table](../formats/README.md). See also [texture metadata](textures.md).
