# Format registry API

[PicSetGo](../README.md) · [Documentation](README.md)

Use `-format-capabilities` to see which operations your build supports
without opening an image. A format key returns one JSON object. `all`
returns an array sorted by key.

```bash
picsetgo -format-capabilities png
picsetgo -format-capabilities all
```

In Go, import the codecs you need and supply a metadata registry.
This example uses all bundled codecs and adapters.

```go
import (
    "fmt"

    "github.com/rabenauge/picsetgo/capabilities"
    _ "github.com/rabenauge/picsetgo/formats/all"
    "github.com/rabenauge/picsetgo/metadata/all"
)

func showFormats() error {
    registry, err := all.NewRegistry()
    if err != nil {
        return err
    }
    for _, c := range capabilities.Registered(registry) {
        fmt.Println(c.Format, c.CanDecode, c.CanEncode)
    }
    if c, ok := capabilities.Lookup("png", registry); ok {
        if c.Encoder != nil {
            fmt.Println("Maximum bits per channel", c.Encoder.MaxBitDepth)
        }
        if c.Metadata != nil {
            fmt.Println("ICC editing", c.Metadata.CanWriteICC)
        }
    }
    return nil
}
```

Both functions return independent snapshots. Pass `nil` for codecs alone.
Lookup trims whitespace and ignores case. Each key appears once, including
keys with only a decoder, an encoder or a metadata adapter. The optional
`decoder` and `encoder` objects keep their own extensions and MIME types.
Check `canDecode` before offering pixel decoding. HEIC can be recognized
even when the build omits libheif. A `paletteExtension` such as `.plt0`
identifies a possible companion file.

The optional `metadata` object includes field operations and constraints.
Use `metadata.format` for adapter calls. ILBM, PBM, ACBM, RGB8, RGBN, DEEP and ANIM share
`iff`. XYZE uses `radiance` and PHM uses `netpbm`. An adapter registered directly for the
codec key takes precedence. Individual files can impose further limits.

## Decoder capabilities

Read `c.DecoderCapabilities` in Go or `decoderCapabilities` in JSON.
The object is present when a decoder is registered. Check `canDecode`
for backend availability first. A true flag applies to at least one
supported variant. Inspect the file to determine which features it uses.

| JSON field | Meaning |
| --- | --- |
| `supportsAnimation` | Decoding can populate `Image.Frames`, including palette cycles and ZX Spectrum FLASH. WebP loads animations. Standard PNG and JPEG XL decoding returns a still. Use `DecodeAnimation` for APNG playback. The `apng` export key shares the `png` decoder and metadata adapter. |
| `supportsTransparency` | Some pixels can be transparent, including binary masks. |
| `supportsHDR` | Native HDR samples are available through the format package, including PFM and PHM through `netpbm.DecodeSamplesContext`. |
| `maxBitDepth` | Maximum retained bits per color channel. For RGBE and XYZE this counts the eight component bits. |
| `supportsMipmaps` | The package lets callers select a stored mip level. |
| `supportsMultipleImages` | Callers can access distinct images such as TPL textures, OpenRaster layers or Amiga icon states. Frames, mipmaps, previews and automatic selection of one rendition are excluded. |
| `supportsEmbeddedPreview` | The package can read a stored preview or thumbnail, as in Camera RAW, EPS or Photoshop files. |
| `supportsCollection` | Native [collection indexing](collections.md) exposes individual entries. Other decoders provide a single-image fallback. |
| `supportsExternalPalette` | The decoder accepts a companion through `DecodeWithPalette`. |
| `supportsStreaming` | `DecodeReader` can dispatch to the decoder's own forward reader. Buffering depends on the codec and input. Seekable reader support alone does not qualify. |

Custom decoders can implement `picsetgo.DecoderFeatureProvider` by returning
`picsetgo.DecoderFeatures` from `DecoderFeatures()`. Use `new(true)` or
`new(false)` for known flags. A nil flag or a zero bit depth means unknown
and is omitted from JSON. The registry derives the last three flags from the
decoder's methods. See the [WASM API](wasm.md#format-capabilities)
for direct JavaScript and worker queries.

## Decoder discovery

Use `picsetgo.RegisteredFormatInfos()` to get the currently registered decoders
as machine-readable data:

```go
infos := picsetgo.RegisteredFormatInfos()
```

The CLI exposes the same data as JSON:

```bash
go run ./cmd/picsetgo -formats-json
```

`Decode` and `Identify` check registered decoders in three stages.

1. `picsetgo.SignatureMatcher` checks file signatures, such as TIFF and NetPBM.
2. `picsetgo.StructureMatcher` checks the file layout for formats without
   a unique signature, such as BTI, WBMP and XWD.
3. `Decoder.Match` applies the remaining heuristics, including file length.

The first match in registration order wins within each stage. A more specific
decoder can take precedence over a matching container signature when both
decoders opt in. For example, TIFF allows the [Camera RAW decoder](formats/camera-raw.md#reading-embedded-previews)
to recognize a RAW file with a TIFF header even if TIFF registered first.
If the selected decoder fails, PicSetGo returns its error without trying
another format.

## Query metadata capabilities

The generated [metadata matrix](metadata/matrix.md) compares all bundled
keys. `nativeEdit` identifies a separate `palette`, `screen` or `blocks`
patch. These direct component edits are outside `canWrite`, which counts
ordinary normalized fields.

Run `picsetgo -metadata-capabilities jpeg` for one adapter or
`picsetgo -metadata-capabilities all` for a JSON object keyed by format.
The `fieldDefinitions` map describes normalized data types, editing groups,
possible multiplicity, copy eligibility and protection. `sensitive` is a hint.
Any free text can contain personal details. Use `fields` and `fieldConstraints`
to check what a specific adapter actually accepts. In Go, `metadata.LookupField`
returns a single definition and `metadata.FieldDefinitions` returns a snapshot
of the full catalog. Adapter-specific keys can exist outside this catalog.
Both commands work without an input image. Selective builds list only the
adapters they include.

In Go, `registry.Formats()` returns the sorted keys. Call
`caps, err := registry.Capabilities("jpeg")` for an independent snapshot.
`CanWrite`, `CanAdd` and `CanRemove` indicate whether at least one normalized
field supports the operation. Use `caps.Fields[metadata.ISO].Set` for the
specific operation and `caps.FieldConstraints[metadata.ISO]` for its accepted
syntax, encoding, units and limits. Missing limits are unspecified.
Use `CanRead` for inspection, `CanRewriteLosslessly` for preserving encoded
pixels during edits, `CanSanitize` for privacy cleanup and `CanWriteICC`
for profile changes. `SupportedFields` lists keys. `SupportsUnicode`,
`SupportsMultipleValues` and `SupportsFrameMetadata` describe the adapter
as a whole. Individual fields can have stricter limits.
`SupportedStandards` includes native packets that may be read-only.
`SupportsRawMetadata` refers to original blocks in `Native`.
`SupportsCustomFields` includes KTX vendor keys configured with `WithTextKeys`.
Validate edits with `registry.Validate(format, patch)`. The writer also checks
the actual packets, remaining space, duplicate tags and file layout.
