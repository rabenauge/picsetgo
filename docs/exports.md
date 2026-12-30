# Native export and context APIs

[PicSetGo](../README.md) · [Documentation](README.md)

For [FITS](formats/fits.md#export), use `fits.Encode` or set
`*fits.EncodeOptions` to choose sample precision and observation keywords.
The output contains the selected grayscale or RGB image.

Use [TGA](formats/tga.md#export) for truecolor output with optional RLE
and [DDS](formats/textures/dds.md#export) or [PS4 GNF](formats/textures/gnf.md#export)
for RGBA8 or BC1–BC7 with optional mipmaps. Choose RGBA8, BC2, BC3 or BC7
for partial alpha in either texture format.

For [Nintendo Switch BNTX export](formats/textures/bntx.md#export-a-texture),
use `bntx.Encode` or supply `*bntx.EncodeOptions` through the registry to
set the texture name, transfer function and number of additional mip levels.

For AVIF still-image export with quality, speed and alpha settings, see
[AVIF export](formats/avif.md#writing). Import `formats/avif` or `formats/all`
to enable it in the shared export API and CLI.

PicSetGo can write Doodle, Koala Painter, Art Studio Hires, Amiga IFF/ILBM and IFF ANIM
through the upstream writer-based export registry. These encoders are strict:
they report unrepresentable input rather than resizing, quantizing colors,
thresholding alpha or inventing a hardware mode.

Import the formats you need, or use `formats/all` to register all bundled
decoders and available native encoders.
See [GIF export](formats/gif.md#export-palettes-and-frame-sizes) for automatic palette selection and frame cropping. The CLI discovers registered native encoders too: use `-export-formats-json`
and `-format doodle`, `-format koala`, `-format artstudio`, `-format ilbm` or `-format anim`. The CLI uses the
default native profile; use typed `FormatOptions` for custom profiles.

```go
import (
    "os"

    "github.com/rabenauge/picsetgo"
    _ "github.com/rabenauge/picsetgo/formats/all"
)

func exportAmiga(img *picsetgo.Image, output string) error {
    f, err := os.Create(output)
    if err != nil {
        return err
    }
    err = picsetgo.Encode(f, img, "ilbm", &picsetgo.EncodeOptions{
        FormatOptions: &picsetgo.ILBMEncodeOptions{
            Hardware: "ocs",
            VideoStandard: "pal",
            Compression: "byterun1",
        },
    })
    closeErr := f.Close()
    if err != nil {
        return err
    }
    return closeErr
}
```

The caller owns the writer. For an application that must preserve an existing
file on failure, write to a temporary file and replace the destination only
after successful encoding and closing. An I/O failure can leave partial output.
The encoders validate image constraints before writing any bytes and propagate
writer failures, including short writes. Do not mutate the input image or
options concurrently with encoding. The native still-image encoders export the primary image with `AnimationAuto`
or `AnimationFirstFrame`. For ANIM, both `AnimationAuto` and `AnimationAllFrames`
write the frame sequence.

## Discovery and diagnostics

`RegisteredExportFormatInfos()` describes the native encoders actually
registered in the process, including format names, extensions, MIME types and
transparency/animation capabilities. This list is independent of `RegisteredFormatInfos()`: a decoder does not
imply an encoder, and PNG, APNG and GIF are built into the same registry. Returned capability slices are independent copies.

`RegisterEncoder` allows additional packages to implement `Encoder`. It returns an error for duplicate names or extensions, invalid metadata and
nil encoders; registrations never replace existing entries. Custom encoders are responsible
for their own validation, resource use and writer handling.

`Encode` wraps failures in `*EncodeError`, retaining the selected format and
the underlying cause through `errors.Is` and `errors.As`. C64 and basic ILBM
constraint failures produce `*EncodeValidationError` with structured `Issues`: code, message,
coordinates and region size. Coordinates are relative to the source raster,
including when its `Bounds().Min` is nonzero. Image-wide issues use -1/-1.
Extended ILBM preparation/validation instead wraps `amigaplanar.ErrInvalid`;
use `errors.Is` to identify it.

`Encode` takes the format name separately from `*EncodeOptions`. Set
`FormatOptions` to `*C64EncodeOptions` for Doodle/Koala/Art Studio or
`*ILBMEncodeOptions` for ILBM. Nil options and typed nil option pointers select
defaults. Foreign option types wrap `ErrInvalidEncodeOptions`.

## C64 Doodle

Format `doodle` writes canonical `.dd` files with load address `$5c00`.
The exact exporter requires 320×200 opaque pixels and at most two native
colors per 8×8 cell. It shares `C64EncodeOptions` with Art Studio, including
custom display palettes and rejection of the shared-background option.
See the [C64 guide](formats/retro/c64.md#c64-doodle-export) for a CLI roundtrip.

## C64 Koala Painter

- Format name: `koala`; output extensions: `.koa` and `.kla`.
- Exactly 10003 bytes: `$6000` load address, bitmap, screen, color RAM and
  shared background code.
- Accepts 160×200 logical pixels. It also accepts the current Koala decoder's
  320×200 physical raster if every horizontal pair has the same native code.
  This lossless native-pixel mapping does not resample arbitrary artwork.
- Each 4×8 logical cell may use the shared background and three other codes.
  Without `C64EncodeOptions.Background`, the encoder picks the lowest code that satisfies
  every cell. An explicit background must be 0–15 and satisfy every cell.
- Fully opaque colors are required; incompatible alpha, colors, dimensions,
  pixel pairs or cell constraints return validation diagnostics.

## C64 Art Studio Hires

- Format name: `artstudio`; output extension: `.art`.
- Exactly 9009 bytes: `$2000` load address, 8000 bitmap bytes, 1000 screen
  bytes and a canonical seven-byte zero trailer.
- Requires 320×200 pixels and at most two native codes per 8×8 cell.
- The decoder accepts this native container in addition to its previous raw
  and load-address variants. It retains the native trailer as a copied
  `Meta["trailer"]` byte slice; those seven bytes are not a border-color byte.
- The encoder writes a new canonical trailer. It does not promise byte-for-byte
  preservation of arbitrary input trailers or other original metadata.

For all three registered C64 encoders, `C64EncodeOptions.DisplayPalette` optionally supplies exactly sixteen
distinct opaque 8-bit RGB colors, with positions corresponding to VIC-II codes
0–15. Other raster inputs must match these colors exactly. Without that option,
the existing PicSetGo C64 display palette is used. No RGB nearest-match occurs.

A paletted image marked with `Image.Format == "koala"`, `"artstudio"` or `"doodle"` is
treated as native C64 data: its indices are the hardware codes, independently
of the display RGB palette. Preserve this wrapper when re-encoding a decoder
result. This lets an application use another C64 display palette without
changing the hardware codes. Native indices must still be 0–15 and their
pixels must be opaque. Hires does not accept the shared-background option.

## Amiga IFF/ILBM

When resaving a decoded 24-bit ILBM, the default encoder retains its 24 RGB
bitplanes. To request 24-bit output for another source, pass
`FormatOptions: &picsetgo.ILBMEncodeOptions{Planes: 24}`.
The encoder writes eight bitplanes each for red, green and blue. It accepts
binary alpha and writes a mask plane when needed. Color channels must be
representable in eight bits. The CLI flag for 24-bit RGB is `-ilbm-24bit`.
The Go API also accepts `Compression` (`"none"` or `"byterun1"`) in this mode.

IFF bitmap metadata uses Go `int` values for `xAspect` and `yAspect`
(DGBL in DEEP, BMHD in other bitmaps) and `[]string` for ordered
`annotations`. Default ILBM export writes these values back, including
duplicate or empty ANNO chunks. ANIM export
writes the comments in their original order in the first ILBM and uses the
source aspect for every bitmap header. The CLI exposes the same fields through
`-info-json`. An optional brush hotspot (GRAB) appears as `grabX` and
`grabY`, relative to the upper-left pixel. Both are Go `int` values in the
range −32768 to 32767. ILBM export writes their current values, and ANIM
export stores them in the first ILBM. Remove both keys to omit the hotspot.
The optional IFF text properties `NAME`, `AUTH` and `(c) ` appear as
`title`, `author` and `copyright` strings. ILBM export preserves their
bytes, including legacy encodings. Edit the corresponding metadata value
to replace a property or delete the key to omit it.

For PCHG, SHAM and CTBL images, default ILBM export preserves the source
display mode, mask plane and scanline palette chunks. The encoder keeps the
original pixel codes where possible and remaps edits that the existing palette
or HAM commands can reproduce on that line. ByteRun1 can be selected for the new
BODY. An unrepresentable edit reports its pixel coordinates. Use 24-plane
export for arbitrary RGB edits with binary alpha.
With the PCHG 32-bit alpha flag set, picsetgo interprets the alpha byte as
straight opacity from 0 to 255. The original format specification reserves its
meaning. [PCHG specification and examples](https://vigna.di.unimi.it/amiga/PCHGLib.zip)

Saving an ACBM as ILBM or extracting the first ANIM frame with
`-animation first -o frame.iff` preserves the source display mode and bitplanes.
ACBM plane rows are reordered into ILBM layout on export.

Saving an 8-bit IFF PBM as ILBM preserves its dimensions, palette register
order, pixel indices and transparency. The encoder writes the chunky PBM
indices as eight ILBM bitplanes. For a partial PBM palette, it also writes
the grayscale defaults needed to reproduce the original colors.

Saving a decoded standard indexed ILBM without a target profile retains
its CAMG mode, BMHD geometry, bitplane count, pixel indices, mask and full
palette, including unused and duplicate registers. AGA sources keep exact
8-bit RGB components. Extra Half-Brite sources retain their six planes,
including the selection of base or half-bright color for each pixel. Setting
only the compression also retains the source profile. For a conversion, specify the desired target in `ILBMEncodeOptions`.
An indexed crop saves with its new dimensions and the original display mode
and palette. For masked images, preserve the crop's source coordinates, as
`SubImage` does, so that the encoder can recover the original indices.

When saving an indexed ILBM, ACBM or PBM decoded with CRNG, CCRT or DRNG chunks, the
default ILBM export retains the source palette order, pixel indices, display
geometry and color cycles. Both uncompressed and ByteRun1 output support
this round trip. An explicit indexed target profile must accommodate the
palette and its register order. Select `-animation first` for a still image,
or `-ilbm-24bit` for direct RGB output.

Default ILBM export preserves the HAM6 or HAM8 display mode and base palette.
For stills with a fixed palette, it rewrites HAM commands as needed to match
edited pixels exactly. A pixel that cannot be reproduced in the source mode
and palette produces an error at its coordinates. Choose 24-bit RGB to store
arbitrary RGB edits. For fixed-palette HAM with color cycles, retaining the
cycles requires matching the original HAM commands. Both uncompressed and
ByteRun1 output support HAM stills.

For indexed output, the following profiles are available.

- Format name: `ilbm`; extensions: `.iff`, `.ilbm`, `.lbm`.
- Hardware: `ocs` (default), `ecs` or `aga`.
- OCS/ECS Lowres supports up to 32 colors on the exact RGB444 grid: each
  expanded 8-bit component is a multiple of 17. AGA supports up to 256 RGB888
  colors. Higher channel precision must be exactly representable in 8 bits.
- Timing: `pal` (default) uses a 320×256 nominal page; `ntsc` uses 320×200.
  Smaller images are supported. These initial profiles are Lowres, non-laced;
  profile metadata does not resize the raster. BMHD aspect is 44:44 for PAL
  and 44:52 for NTSC, matching pixelEdith's current Lowres profiles.
  CAMG stores the explicit Lowres ModeID (`0x00021000` for PAL,
  `0x00011000` for NTSC), independently of the destination's default monitor.
- Compression: `none` (default) or `byterun1`. Compression packets are limited
  to one word-padded plane row. Chunk sizes exclude their even-byte padding.
- Binary transparency is stored in a separate interleaved mask plane only
  when needed. Partial alpha is rejected. Transparent hidden RGB is ignored.
- A valid paletted source retains visible indices and their palette entries.
  Otherwise, an exact palette is derived in raster order; there is no color
  quantization. Unused trailing entries may be removed and remaining palette
  storage is padded deterministically to the required bitplane count.
These defaults remain the basic Lowres path. Setting `ILBMEncodeOptions.ModeID`,
`Interlaced`, an indexed plane count or `Palette` selects the extended indexed path. Available
mode IDs are `ocs-indexed`, `ocs-hires-indexed`, `ocs-ehb`,
`ecs-superhires-indexed`, `aga-indexed`, `aga-hires-indexed` and
`aga-superhires-indexed`. Hardware defaults to the selected mode's first
supported hardware. PAL/NTSC and interlace determine CAMG, aspect and nominal
page size; overscan raster dimensions are independent of that nominal page.
ECS SuperHires uses four colors on the RGB222 grid. EHB uses 32 base registers
and their half-bright colors; exact preparation requires an ordered palette.
For Amiga animation output, use the separate [ANIM encoder](formats/retro/amiga.md#amiga-anim-export).

`formats/amigaplanar.PrepareContext` performs exact indexed preparation;
`AnalyzeContext` reports constraints, and `ConvertContext` explicitly performs
lossy color conversion. These are separate operations. `iff.EncodeIndexedContext`
accepts the native `amigaplanar.Raster` directly and retains ordered/unused
registers and validated extra static chunks. The generic image exporter does
not infer these chunks or a display profile from source metadata.

`formats/amigaraw.DecodeContext` and `EncodeContext` provide explicit headerless
planar input/output. Supply geometry, bitplane count, layout, palette, mask and
profile information separately. RAW does not carry this metadata and is not
registered for automatic detection. `amigaplanar.WritePlanar` provides the
shared row writer. The extended APIs limit rasters to 16384 pixels per axis,
16 Mi pixels overall and 64 MiB of encoded output; extra preserved chunks are
also bounded. Analysis/conversion further limit OCS/ECS sources to 4096 pixels
per axis; AGA allows 16384. Conversion can use explicit resizing for larger sources.

The indexed ILBM encoder retains bounded index/alpha planes and row scratch buffers,
not an additional whole encoded BODY. C64 encoders use their fixed-size native
containers. These export bounds do not change the existing decoder limits;
application-controlled decode budgets remain a separate integration task.

Format references: [Amiga ILBM specification](https://wiki.amigaos.net/wiki/ILBM_IFF_Interleaved_Bitmap)
and [Amiga display database ModeIDs](https://wiki.amigaos.net/wiki/Display_Database#ModeID_Identifiers).

## ZX Spectrum SCR context APIs

`formats/zxspectrum` exposes standalone `InspectContext`, `DecodeContext`,
`EncodeContext`, `AnalyzeContext` and `ConvertContext`. These are explicit package
APIs; they do not register a new generic `picsetgo.Encode` encoder or alter the
legacy SCR decoder. SCR is exactly 256×192 pixels / 6912 bytes, with shared INK/PAPER
and BRIGHT per 8×8 cell. The canonical palette has normal 205 / bright 255 components;
black has two register codes. Static decode retains FLASH in `Attributes` and
`FlashCells`, without synthesizing animation. A nil profile assumes 48K/PAL and
reports a warning; a non-nil profile is provenance retained as supplied.

`DecodeContext` owns all result arrays independently. Source images and encode
options/components are borrowed only until return and must not be concurrently
modified. `InspectContext().PayloadBytes`, `AnalysisBytes` and `ConversionBytes`
provide conservative reservation allowances; callers manage their own budgets.
Sources are limited to 16 Mi pixels and 16384 per axis. Context cancellation and
writer errors propagate, including accepted byte counts and short writes.

**Native preservation is a low-level operation:** supplying `EncodeOptions` with
`FormatID: zxspectrum.FormatID` and complete 6144-byte `Bitmap` plus 768-byte
`Attributes` preserves those bytes even if preview pixels are stale. Editor
callers must independently prove those components match their current committed
pixels and palette before using this path. A partial pair or other format ID
regenerates from preview RGB, clears FLASH and may lose colors. Analysis alone
does not prove indexed provenance, transparency or roundtrip fidelity.

`ConvertContext` explicitly maps to the fixed palette and reduces each cell to
INK/PAPER with shared BRIGHT. It supports `none`, `bayer2`, `bayer4` and
`floyd-steinberg` dithering. Dimension changes require `nearest`, `crop` or `pad`;
crop/pad use top-left placement with optional background. It returns the actual
canonical native preview and report. Hidden RGB participates in conversion and
cell checks; alpha-zero pixels are excluded from global visible-color analysis.
Output writers are caller-owned; use an atomic destination if partial failure
must leave an existing file intact.

## C64 memory and bitmap context APIs

`formats/c64raw` provides `Inspect` and `DecodeContext` for explicitly described
VIC-II memory. `Options.ModeID` selects `hires-bitmap`, `multicolor-bitmap`,
`standard-char`, `multicolor-char` or `extended-background-char`. Pass screen,
color RAM and background registers through `Options.Components` as required
by the mode. Bitmap modes need 8000 bitmap bytes and 1000 screen bytes;
multicolor also needs 1000 color RAM bytes. A missing character screen requests
a glyph sheet; an explicitly present empty screen requests a blank screen.
A nil palette selects `DefaultPalette()`. Returned pixels, indices and palette
are independent of the input. No RAW format guessing is added to the registry.

`formats/c64bitmap.ConvertContext` prepares a native raster from exactly
320×200 Hires or 160×200 logical multicolor pixels. It can reduce colors within
cell constraints, honor color assignments/pins and retain an optional border.
Conversion uses RGB, including hidden RGB, and does not resize. `ValidateContext`
and encoding validate the resulting native codes without further quantization.
`ComponentsContext` returns owned bitmap, screen, color RAM and register data.
`EncodeContext` accepts `c64.koala`, `c64.art-studio`, `c64.doodle` or `c64.raw`.
RAW export writes the bitmap only; save its companion components separately.
These are explicit Go APIs, separate from the strict registered image encoders.

## Atari native context APIs

`formats/atarist` supports DEGAS, compressed DEGAS, NEOchrome and raw planar
ST/STE rasters, with inspection, decoding, analysis, conversion and encoding.
See the [Atari guide](formats/retro/atari.md#native-atari-stste-degas-export) for mode IDs,
PI/PC examples and native profile details.

`formats/atari8` exposes `HeaderContext`, `DecodeContext`, `AnalyzeContext`,
`ConvertContext` and `EncodeContext`, plus `Probe`, `ModeInfo` and
`CanonicalPalette`. The handoff's ANTIC/GTIA modes cover GR8, GR9, MIC, PIC,
raw bitmap and character data, with PAL/NTSC palettes. Raw input requires an
explicit mode and its companion components. Decoded results retain owned
native components, indices, profile, preview and warnings.

Character export writes screen memory as its primary file; charset and register
buffers remain companions. Automatic RGBA-to-charset conversion is unavailable.
The imported converter accepts its dither option names but currently quantizes
without dithering. Analysis and native encoding are not a guarantee of strict
hardware export approval. These APIs do not replace the registered
`formats/atari8scr` Graphics 0 decoder or add a generic CLI encoder.

## NetPBM and PFM sample APIs

`formats/netpbm.InspectSamples` and `DecodeSamplesContext` cover P1–P7,
all six PAM tuples, grayscale/RGB PFM (`Pf`/`PF`) and PHM (`Ph`/`PH`).
`SampledImage` retains native `[]uint16` or `[]float32` samples independently
of its sRGB preview.
Integer color preview uses the BT.709 transfer curve. Alpha stays linear.
PFM and PHM preview options control row order, exposure and Reinhard/clip tone mapping.
`RenderSamplesContext` can regenerate the preview without changing native
samples. Negative samples are retained, with a warning when clipped for
preview. Nonfinite samples are rejected.

PHM input has `SampleType: "float16"`. Every finite sample expands exactly
to `float32` in `Floats`. To write these values as PFM, pass
`SampleEncodeOptions{FormatID: "netpbm.pfm"}`. This preserves sample values
and scale. PHM encoding is unavailable.

`ConvertSamplesContext` explicitly converts an `image.Image` to the selected
native sample layout. Integer `MaxSampleValue` ranges from 1 to 65535; dithering is
limited to bilevel output. Converting transparency to a layout without alpha
requires an explicit background. `EncodeSamplesContext` writes native samples;
`SampleEncodedSizeContext` measures the same encoded output before writing.
Encoded input/output is bounded to 64 MiB and rasters to 16 Mi pixels;
native sample arrays and preview/working buffers can together exceed 64 MiB.
The standard PicSetGo import returns an sRGB preview for PFM and PHM using bottom-up
rows and Reinhard tone mapping. Use the package APIs for native float samples
and sample-preserving exports.

## Ownership and testing

Context API inputs and writers are borrowed for the synchronous call; callers
must not mutate them concurrently. Returned native buffers belong to the caller.
Cancellation and writer errors must be checked; a failed write can leave partial
output. Use a temporary destination if an existing file must survive failure.
Size estimates help callers reserve working memory, but are not a global budget.

Reference images and native memory dumps are real files under `testimgs`, with
JSON manifests holding metadata and file references. See
[testing.md](testing.md#native-handoff-apis) for targeted commands and provenance.
