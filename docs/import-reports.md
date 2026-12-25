# Check for loss during import

[Documentation](README.md) · [Image collections](collections.md) · [Export pixel reports](pixel-reports.md)

PicSetGo compares declarations in the source file with the raster returned
by the decoder. This can reveal reduced precision, a substituted preview or
missing frames before you choose an output format.

For example, the default PFM decoder exposes an 8-bit preview of 32-bit
floating-point samples. A PNG export can preserve that preview exactly.
The import report then says `limited` and the export report says `identical`.
Use the [NetPBM sample API](exports.md#netpbm-and-pfm-sample-apis) to access
the original PFM values.

For [FITS](formats/fits.md#access-original-samples-in-go), the report
compares source precision with the 16-bit display raster. A finding such
as `float_to_integer` describes that preview. The Go decoder also keeps
the selected image's original samples in `fits.Image.Pix`.

## Command line

```sh
picsetgo -import-report testimgs/netpbm/rgb-be.pfm
picsetgo -import-report-json testimgs/gif/trailing-second-frame.gif
picsetgo -entry 2 -import-report testimgs/gif/disposal-transparent.gif
picsetgo -import-report-json -pixel-report-json -o copy.png input.pfm
```

The first three commands decode the input without writing an image.
`-import-report` writes a summary to stderr. `-import-report-json` reserves
stdout for one JSON object. Use it separately from `-info`, `-info-json`
and `-preview`. Decoder warnings still go to stderr.

Use `-o` for a single export. When both JSON flags are present, the result
contains `importReport` and `pixelReport`. An import finding is advisory.
`-strict-pixels` continues to check the export against the decoded raster.
Metadata-only operations, collection listings and ZIP exports do not produce
an import report.

## Reading the report

| Status | Meaning |
| --- | --- |
| `limited` | At least one structural limitation was detected. Inspect `findings`. |
| `no_issue_detected` | Available sample information could be checked and no limitation was found in the properties inspected. |
| `unverified` | The report lacks sufficient information. See `reason`. |

`source` describes available header information. `decoded` describes the
returned pixels. Missing properties are unknown. `source.sampleBits` is the
maximum declared channel precision. `decoded.sampleBits` refers to the
primary raster, including palette colors for indexed images. For OpenEXR
and Radiance, linear floating-point samples can remain available alongside
an SDR display preview.

Each finding has a stable `code` and a human-readable `message`.

| Code | What the decoder exposed |
| --- | --- |
| `float_to_integer`, `bit_depth` | Integer samples in place of floating-point samples, or lower sample precision. |
| `alpha_channel`, `opaque_stp` | A color model without alpha despite declared transparency, or TIM pixels rendered opaque because blending depends on GPU state. |
| `dimensions` | Fewer pixel positions than declared. Rotating an image preserves the count. |
| `frames` | Fewer frames than declared, only an APNG poster, or the first displayed JPEG XL frame. |
| `embedded_preview` | A preview such as the JPEG embedded in a camera RAW file. |
| `channels`, `tile_levels` | Omitted OpenEXR or Photoshop channels, or only the highest OpenEXR tile level. |
| `composite` | A saved Photoshop composite or Krita projection without editable layers. |
| `collection_subset`, `texture_subset` | One view of a multi-image file or texture. Check the [collection API](collections.md) for other available entries. |

Selecting a frame, page, icon, layer or texture level scopes the report to
that entry. The other entries remain outside the comparison. Selecting an
embedded preview still identifies it as a preview.

The report cannot count changed pixels or prove a lossless decode. A lower
sample depth may still represent every value in a particular file. Checks
depend on the format, the registered metadata adapters and the declarations
available in that file. Keep decoder warnings alongside the report. Color
accuracy, prior compression losses, playback timing and metadata transfer
are outside its scope.

## Go

Import `github.com/rabenauge/picsetgo` and side-effect import
`github.com/rabenauge/picsetgo/formats/all` for the bundled decoders and
metadata adapters.

```go
func inspect(data []byte) (*picsetgo.Image, picsetgo.ImportReport, error) {
    img, err := picsetgo.Decode(data)
    if err != nil {
        return nil, picsetgo.ImportReport{}, err
    }
    return img, img.ImportReport(data), nil
}
```

Pass the original bytes before modifying the image. The report reads the
collection index and native metadata when available. It requires no second
pixel decode. If you already have the headers, use
[`AnalyzeImport`](../import_report.go) to reuse them. For example, after
`img, err := collection.Decode(index)` succeeds, use the same index to read
the native metadata.

```go
m, err := collection.Metadata(index)
if err != nil {
    return err
}
report := picsetgo.AnalyzeImport(img, picsetgo.ImportSource{
    Metadata: m.Metadata, Collection: collection, Entry: &m.Entry,
})
fmt.Println(report)
```

## Browser and WebAssembly

The browser converter displays the report below the source preview. A
successful `picsetgoOpen`, `picsetgoSelectEntry` or `picsetgoConvert` with
decoded pixels returns `importReport` with an additional `summary` string.
Metadata-only opens omit the report. The worker forwards it in `result`.

```js
const result = picsetgoOpen(bytes);
if (result.error) throw new Error(result.error);
if (result.importReport) console.log(result.importReport.summary);
```
