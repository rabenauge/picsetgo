# Atari graphics

[Documentation](../../README.md) · [Format support](../README.md)

<!-- formats: atari8-scr degas neochrome gemimg -->

## Input

- Atari 8-bit Graphics 0 character screen dumps (`.gr0`, `.asc`, and 960/1024-byte `.scr`)
- Atari ST DEGAS `.pi1/.pi2/.pi3` and compressed DEGAS Elite `.pc1/.pc2/.pc3` decoder
- Atari ST NEOchrome `.neo` decoder
- GEM .IMG decoder for 16-color Atari ST/PC images

## CLI example

```sh
picsetgo -info screen.pi1
picsetgo -o screen.png screen.neo
```

## Edit DEGAS and NEOchrome palettes

Use `metadata/retro.RewriteAtari` to change the palette of an existing
`degas` or `neochrome` file. The writer validates up to 1 MiB of input and
copies the original screen, including PackBits packets, animation records
and unrelated header and trailer bytes. A palette change can alter the
displayed image even though every pixel index remains the same.

For example, to set register zero to ST red in a DEGAS file, use a reader
`src` and a separate writer `dst` with the `metadata` and `metadata/retro`
packages.

```go
patch := retro.AtariPatch{
    ColorRegisters: []metadata.ColorRegister{{Index: 0, Value: 0x0700}},
}
return retro.RewriteAtari(ctx, "degas", src, dst, patch)
```

Choose one representation per patch.

- `{"colorRegisters":[{"index":0,"value":1792}]}` replaces one complete
  16-bit palette word, including its STE and reserved bits. The file stores
  16 words in all modes. Indices must be unique and in the range 0–15.
- `{"palette":["#000000ff","#ff0000ff","#00ff00ff","#ffffffff"]}` sets the
  four visible colors of a medium-resolution screen. Supply the entire
  `Metadata.Retro.Palette` table in index order, with 16 entries for low
  resolution or four for medium. This form changes only the ST color bits.
  Each entry must be opaque `#rrggbbaa`. Exact channel levels are 0, 36, 72,
  109, 145, 182, 218 and 255. The writer rejects colors that need rounding.

High resolution uses two entries, black and white. DEGAS also accepts white
followed by black, changing only the polarity bit of register zero. NEOchrome
high resolution has a fixed black-then-white display. Atari 8-bit Graphics 0
dumps have no stored palette or color registers, so the writer rejects them.
The optional 64 padding bytes in a 1024-byte dump are left uninterpreted.

## Atari ST/STE inspection, decoding and conversion

`formats/atarist` also provides the handoff's separate APIs:

| API | Purpose |
| --- | --- |
| `Inspect` / `InspectContext` | Validate input and report format, dimensions, planes and storage allowance |
| `DecodeContext` | Return owned pixel, index, palette and native component buffers, metadata and warnings |
| `AnalyzeContext` | Check dimensions, visible color count and hardware color constraints |
| `ConvertContext` | Explicitly convert an image into an owned native raster and preview |

Use `Options.FormatID` to select a format, or leave it empty for detection of
DEGAS/NEOchrome. `Options.Filename` can disambiguate NEOchrome and report DEGAS
extension mismatches. RAW always needs `FormatID: "atari-st.raw-planar"` and
`ModeID`; Low/Medium also need `Options.Palette`. RAW input may include trailing
bytes, retained in `Components["screen"]`; its rendered screen uses the first
32000 bytes. RAW export writes only the screen.

Decoding interprets STE palette bits and reports the hardware actually used,
so passing the returned profile to the encoder preserves that interpretation.
Without explicit timing, PAL is assumed. PI3/PC3 honor monochrome palette-word
polarity; RAW High uses white/black. The returned component buffers, palette,
pixels and profile pointer are independent of the borrowed input.

`ConvertContext` takes a `Target` and `ConvertOptions`. `Resize` accepts
`none` (default), `nearest`, `crop` or `pad`; mismatched dimensions require an
explicit choice. `Dither` accepts `none` (default), `bayer2`, `bayer4` or
`floyd-steinberg`. Conversion reduces colors to the selected hardware palette
and reports its steps. As in the fork, conversion uses RGB even at transparent
pixels and returns opaque output; analysis ignores fully transparent pixels.

For a source `image.Image` named `source`:

```go
converted, err := atarist.ConvertContext(context.Background(), source,
    atarist.Target{FormatID: "atari-st.neochrome", ModeID: "st-low"},
    atarist.ConvertOptions{Resize: "nearest", Dither: "floyd-steinberg"})
if err != nil {
    return err
}
_, err = atarist.EncodeContext(context.Background(), writer, converted.Raster,
    "atari-st.neochrome", atarist.EncodeOptions{})
return err
```

These APIs are not registered with `picsetgo.Encode`, `picsetgo.Decode` or the
CLI. The existing `degas` and `neochrome` decoders retain their ST palette
behavior; use `atarist.DecodeContext` for STE previews. Unpacked reference
images, conversion PNGs and native buffers are in `testimgs/atarist`.

```sh
go test ./formats/atarist ./internal/rasterconvert
```

## Native Atari ST/STE DEGAS export

The handoff's `formats/atarist` package provides `EncodeContext` for native
indexed rasters. It writes uncompressed or PackBits-compressed DEGAS:

| `Raster.ModeID` | Dimensions | Colors | Uncompressed | Compressed |
| --- | --- | --- | --- | --- |
| `st-low` | 320×200 | 16 | `.pi1` | `.pc1` |
| `st-medium` | 640×200 | 4 | `.pi2` | `.pc2` |
| `st-high` | 640×400 | 2 | `.pi3` | `.pc3` |

Select `"atari-st.degas"` (or an empty format string) for PI files and
`"atari-st.degas-compressed"` for PC files. Compression preserves the native
indices and palette words and uses the handoff's 40-byte PackBits blocks.

Supply `Raster.Indices` in row-major pixel order, with exactly width × height
bytes. An index outside the mode's color range is rejected before writing.
`Profile.Hardware` selects `st` (default) or `ste`. As in the handoff, the first
16 palette entries are rounded to the hardware's 3-bit or 4-bit component grid;
missing entries become black, later entries and alpha are not stored. This is
a native raster API, with no RGB-to-index conversion or resizing. PI3 uses
monochrome indices; the low bit of palette word zero controls polarity.

For example, inside a function returning `error`, with imports `bytes`,
`context`, `image/color`, `os` and
`github.com/rabenauge/picsetgo/formats/atarist`:

```go
raster := atarist.Raster{
    ModeID: "st-low", Width: 320, Height: 200,
    Indices: make([]byte, 320*200),
    Palette: []color.NRGBA{{A: 255}, {R: 255, G: 255, B: 255, A: 255}},
}
raster.Indices[0] = 1
var output bytes.Buffer
warnings, err := atarist.EncodeContext(context.Background(), &output, raster,
    "atari-st.degas", atarist.EncodeOptions{})
if err != nil {
    return err
}
// Inspect warnings before saving if preserved source sections were supplied.
_ = warnings
return os.WriteFile("example.pi1", output.Bytes(), 0644)
```

For compressed output, change the format above to `"atari-st.degas-compressed"`
and save as `example.pc1`.

An optional `ColorAnimation` is an opaque 32-byte DEGAS Elite footer. Unknown
`degas.trailing` sections are omitted with a warning by default. Compressed
output retains them after the footer when `EncodeOptions.PreserveUnknown` is
true. Uncompressed output always omits them, matching the handoff's behavior.
Output including preserved data is limited to 64 MiB and validated before
writing; cancellation and writer errors are propagated.
`VideoStandard` defaults to PAL and accepts NTSC for Low/Medium; the file does
not store timing. Interlaced profiles are rejected.

The same native API also supports `"atari-st.neochrome"` (`.neo`, ST Low only)
and `"atari-st.raw-planar"` (all three modes). NEOchrome writes a 128-byte
header and 32000-byte screen; `ColorAnimation` may contain up to eight bytes,
with shorter values zero-padded. Longer values are rejected rather than
truncated. RAW writes the 32000-byte interleaved screen without a palette or
header. NEOchrome and RAW do not append DEGAS footers or arbitrary sections.

## Current Atari 8-bit Graphics 0 limitations

The Atari 8-bit decoder renders 40x24 character screen dumps with the standard
128-character 8x8 font, including inverse-video screen codes. Because raw
GR0/ASC/SCR files contain no palette or font metadata, output uses the
monochrome reference colors black and `#EEEEEE`. Custom companion fonts and
color files are not loaded yet.

## Current DEGAS limitations

The DEGAS decoder supports standard Atari ST low, medium, and high resolution
screen images in uncompressed DEGAS and PackBits-compressed DEGAS Elite files.
TT extended PI4/PI5/PI6 variants and color animation playback are not decoded
yet.

## Current NEOchrome limitations

The NEOchrome decoder supports standard Atari ST `.neo` still images in low,
medium, and high resolution. The 640x400 virtual-canvas variant and color
animation playback are not decoded yet.
