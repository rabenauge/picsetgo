# Amiga IFF images and animations

[Documentation](../../README.md) · [Format support](../README.md)

<!-- formats: iff ilbm acbm pbm rgb8 rgbn deep anim mayaiff -->

## Input

- IFF/ILBM decoder for paletted images with 1 to 8 bitplanes
- IFF/ILBM decoder for 24-bit planar RGB images
- IFF/ACBM decoder for Amiga contiguous bitplane images
- IFF/ILBM HAM6/HAM8 and EHB display modes
- IFF/ANIM decoder for ANIM-5, ANIM-7 and ANIM-8 animations
- IFF/PBM decoder for 8-bit chunky paletted images
- IFF/ILBM uncompressed BODY, ByteRun1, and Atari ST VDAT compression

### RGB8, RGBN and DEEP

The [RGB8 and RGBN](https://wiki.amigaos.net/wiki/RGBN_and_RGB8_IFF_Image_Data)
decoders read run-length encoded RGB with 8 or 4 bits per channel. Genlock
pixels become transparent and retain their RGB values. RGBN maps each
4-bit sample to the full 8-bit range by multiplying by 17.

The [DEEP](https://wiki.amigaos.net/wiki/DEEP_IFF_Chunky_Pixel_Image) decoder
uses the component order in DPEL and the bitmap dimensions in DLOC, falling
back to the display dimensions in DGBL. It imports the first DBOD and warns
if more follow. Supported layouts include packed RGB with 1 to 16 bits per
channel, optional alpha or opacity, and TVPaint premultiplied alpha.
Compression options are raw, whole-pixel RLE and TVDC for 8-bit elements.
Extra elements such as depth buffers are skipped. Huffman and JPEG compression
and non-RGB color models are unsupported.

All three formats use the [`iff` metadata adapter](../../metadata/reading.md#iff-metadata).
It can [edit text and pixel aspect ratio](../../metadata/editing.md#edit-iff-metadata)
without re-encoding the image. Use `-metadata-json` to see the stored channel depths.

```sh
picsetgo -metadata-json picture.deep
picsetgo -o picture.png picture.rgb8
```

## Output

- Amiga IFF/ILBM indexed and 24-bit RGB images (`.iff`, `.ilbm`, `.lbm`), with optional ByteRun1 compression
- Amiga IFF ANIM indexed animations (`.anim`)

## Image collections

ANIM playback steps include the effect of earlier reference bitplanes. See [entry selection](../../collections.md).

## Bitmap variants and limitations

The IFF bitmap decoders read indexed and 24-bit planar ILBM, ACBM contiguous
bitplanes, HAM6/HAM8, Extra Half-Brite (EHB), 8-bit chunky PBM and Atari ST
VDAT-compressed bitplanes. ANIM-5, ANIM-7 and ANIM-8 can be exported to GIF or ANIM.

For IFF bitmaps, `-info-json` and the Go API expose the pixel aspect as
`xAspect` and `yAspect` and list ANNO comments in file order under `annotations`.
The aspect comes from DGBL for DEEP and BMHD for the other bitmaps.
ILBM and ANIM export preserve the source aspect and comments. ANIM stores the
comments in its first ILBM frame. An explicit indexed display profile supplies
its own pixel aspect. Optional GRAB brush hotspots use signed pixel coordinates
`grabX` and `grabY` and survive ILBM and ANIM export.

Saving an ACBM as ILBM or extracting an ANIM still with `-animation first`
preserves the source mode, bitplanes and palette, including AGA images.

PCHG can change palette registers on individual scanlines in indexed, EHB and
HAM images. The decoder reads RGB444 and 32-bit records, including Huffman
compression. Sliced HAM (SHAM) and Dynamic HiRes/HAM (CTBL) images can
also supply a different palette on each scanline. In interlaced SHAM images
each palette covers two lines. The default ILBM export retains the original
scanline palette chunks and bitplanes.

Palette animation supports CRNG, Graphicraft CCRT and Deluxe Paint IV DRNG.
DRNG cycles can combine nonadjacent palette registers with explicit RGB colors.
EHB derives half-bright colors from the current base registers on every frame.
HAM6 and HAM8 replay the hold-and-modify commands on each scanline as the
registers change. Mask planes and transparent pixels retain their opacity.

The default ILBM export preserves cycle chunks and the registers they use,
including colors absent from the first frame. HAM6 and HAM8 stills retain
their original pixel commands and base palette. Rendered cycle previews have
a minimum delay of 20 ms and a limit of 120 frames.

## Editing stored palette colors

`metadata/iff.RewritePalette` edits an existing `CMAP` in ILBM, ACBM, PBM
or ANIM. Each color consists of three bytes, one per RGB component.
The following example changes register 1 to red and writes the result to
a separate stream.

```go
patch := iff.PalettePatch{
    ColorRegisters: []metadata.ColorRegister{{Index: 1, Value: 0xff0000}},
}
return iff.RewritePalette(ctx, src, dst, patch)
```

The same patch in JSON uses a decimal RGB value.

```json
{"colorRegisters":[{"index":1,"value":16711680}]}
```

Alternatively, supply `palette` as a list of `#rrggbb` or `#rrggbbff` colors
with exactly one value for each stored entry. The selected scope must
contain a single `CMAP` with 1 to 256 colors. Each register index can
appear once. Omit `frame` for the outer FORM or specify a zero-based
direct ILBM frame of ANIM. A frame inheriting its palette has no local
`CMAP` to edit.

The editor preserves bitplanes, transparency declarations, cycles, scanline
overrides, animation deltas, padding and unrelated chunks. Changing a
base register can affect subsequent frames or many pixels, including HAM
runs and EHB colors. Scanline overrides can still replace the edited color.
See the [EA IFF specification](https://wiki.amigaos.net/wiki/EA_IFF_85_Standard_for_Interchange_Format_Files)
for the scope of FORM-specific chunks. The adapter retains `TEXT` as native
data. For a descriptive comment use `ANNO` through the
[metadata editor](../../metadata/editing.md#edit-iff-metadata).

## Additional read-only metadata

These readers inspect headers without decoding the image. They do not
provide pixel import, rewriting or sanitization for the following variants.

- The `iff` adapter reads `FORM RGFX`. It reports dimensions, page size,
  compression, pixel width and color model from `RGHD`, the stored
  `RCOL` palette and the `RSCM` mode when available. `RBOD` is indexed by
  offset and size. See [KDE’s RGFX header and palette reader](https://github.com/KDE/kimageformats/blob/master/src/imageformats/chunks.cpp#L3064-L3326).
- For [CD-i FORM IMAG](https://www.icdia.co.uk/authoring/IFF.docs.pdf#page=21),
  the `iff` adapter reads `IHDR` dimensions, color model and pixel depth,
  optional `IPAR` geometry and `PLTE` colors. Register numbers include the
  palette’s starting offset. The reader indexes the `IDAT` image data.
- [Maya IFF](https://download.autodesk.com/us/Maya/2009help/files/Maya_Image_File_Format__IFF_Introduction_to_the_image_library.htm)
  uses a separate `mayaiff` adapter for four-byte-aligned `FOR4 CIMG` images.
  It reads 24- or 32-byte `TBHD` headers, reports dimensions, RGB or RGBA
  channel depths and compression when known, and retains top-level `HIST`,
  `VERS`, `CLPZ` and `ESXY` payloads. Native data is limited to 16 MiB.
  Seekable inputs skip tile groups. See also the
  [TBHD layout](https://github.com/KDE/kimageformats/blob/master/src/imageformats/chunks.cpp#L1757-L1878).

## Amiga ILBM export

Import `formats/iff` or `formats/all` to enable format `"ilbm"` and the
`.iff`, `.ilbm` and `.lbm` output extensions. Saving a decoded indexed ILBM
preserves its display mode (CAMG), bitplane count, palette registers and page
geometry. AGA images keep their native depth and RGB precision. Extra Half-Brite
images keep their six bitplanes, including the bit that selects half brightness.
This works with the CLI and the `*picsetgo.Image` returned by the Go decoder.
For new indexed images, the default export profile is OCS/PAL Lowres.

`FormatOptions` accepts `*picsetgo.ILBMEncodeOptions`. For the basic Lowres path:

- `Hardware`: `"ocs"` (default), `"ecs"` or `"aga"`. OCS/ECS accept up to
  32 colors with RGB components that are multiples of 17. AGA accepts up to
  256 colors with exact 8-bit RGB components.
- `VideoStandard`: `"pal"` (default, up to 320×256) or `"ntsc"` (up to
  320×200). CAMG, pixel aspect and page dimensions describe the selected timing.
- `Compression`: `"none"` (default) or `"byterun1"`, applied per bitplane row.

There is no resizing or color reduction. Partial alpha and colors outside the
selected hardware's constraints are rejected before writing. Compatible
paletted input retains visible color indices; unused trailing palette entries
may be removed. When resaving indexed IFF images with CRNG, CCRT or DRNG color
cycles, the default export retains the cycle chunks, palette order and source
display geometry.

Setting `ModeID`, `Interlaced`, an indexed plane count or an ordered `Palette` selects the
extended indexed path: OCS/ECS/AGA, Hires, SuperHires, EHB, interlace and
overscan. `formats/amigaplanar` supplies exact preparation, analysis and explicit
color conversion; `formats/amigaraw` supplies raw planar import/export.
See the [native API details](../../exports.md) for the indexed export profiles.

A decoded 24-bit ILBM saves as 24-bit RGB automatically. To convert another
image to 24-bit ILBM, pass `&picsetgo.ILBMEncodeOptions{Planes: 24}` or use
`-ilbm-24bit` on the CLI. Each color channel has eight bits.
A mask plane preserves binary transparency. Set `Compression: "byterun1"`
in Go to compress the output. This command converts a PNG to 24-bit ILBM.

```sh
go run ./cmd/picsetgo -ilbm-24bit -o artwork.iff artwork.png
```

The following commands save an indexed ILBM in its source mode and read it
back as PNG.

```sh
go run ./cmd/picsetgo -format ilbm -o /tmp/example.iff testimgs/iff/ilbm_1plane_checker.iff
go run ./cmd/picsetgo -o /tmp/ilbm.png /tmp/example.iff
```

## Amiga ANIM export

Use an `.anim` output path to save a sequence as Amiga IFF ANIM. For example,
this converts an animated GIF, including offset overlays and their disposal.

```bash
go run ./cmd/picsetgo -o animation.anim input.gif
```

To resave a decoded HAM6 or AGA HAM8 animation with its original pixel commands,
base palettes and deltas, keep the frames and their pixels in source order:

```bash
go run ./cmd/picsetgo -animation all -o copy.anim testimgs/iff/Tie.iff
```

Frame durations, pixel aspect, brush hotspot and comments can be edited
before native export. Pixel edits use the indexed encoder and must fit its palette.

The Go equivalent is `picsetgo.Encode(w, img, "anim", nil)` with
`formats/iff` or `formats/all` imported. For indexed output the encoder writes ILBM
frames and stores subsequent changes as ANIM-5 byte-vertical deltas where
representable. It supports up to 256 opaque colors per frame and binary
transparency. Frame delays use 1/60-second ticks. Select `-animation first`
to write a single-frame ANIM.

Frames that require all 256 opaque colors plus transparency use a separate
mask plane in a full bitmap. When the colors in these masked frames change,
picsetgo reads each palette. FFmpeg 7.1.5 can continue displaying the first
palette. Some players also require delta frames for updates to ordinary
indexed images.

## IFF ANIM to animated GIF

To convert an ANIM-5, ANIM-7 or ANIM-8 file (`.anim` or `.iff`) to GIF, run

```bash
go run ./cmd/picsetgo -o animation.gif input.anim
go run ./cmd/picsetgo -format gif -o animation.gif input.iff
```

Selecting a `.gif` output path enables GIF export automatically. The library
equivalent is `picsetgo.DecodeFile` followed by `picsetgo.EncodeGIF`.
All decoded ANIM frames are exported with their frame delays and palette
changes, and the GIF loops continuously. The decoder rounds elapsed time from
1/60-second ticks to centiseconds at each frame boundary. For example, 60 frames
of two ticks each take exactly two seconds in the exported GIF. Transparent pixels remain transparent
and moving pixels do not leave trails between frames. Up to 256 colors per
frame, including a transparent entry, are preserved exactly; richer images
such as HAM frames are quantized to fit a GIF palette.

ANIM-5 supports replacement and XOR byte-vertical deltas. ANIM-7 and ANIM-8
support both 16-bit and 32-bit vertical deltas. An animation can start with
a full ILBM bitmap or an ANIM-7/8 delta against cleared bitplanes. Later frames
can switch delta methods or supply a new full bitmap. Animation input supports
up to eight color bitplanes. PNG exports the first frame.

For palette cycles and monitor data, see [retro graphics metadata](../../metadata/reading.md#retro-graphics).

See the [metadata adapter reference](../../metadata/adapters.md) for field support and editing restrictions.
