# Metadata round trips, 2026-12-22

**All 72 photo round trips recovered the original normalized fields.**
The initial run on `dd75c77` lost the embedded ICC profile in all 12
profile tests without warning. With ICC transfer enabled, all ten exports
to compatible formats retained the profile byte for byte. JP2 reported
the loss under `preserve` and rejected the conversion under `strict`.

Use a metadata edit when the pixels can stay as encoded. For conversions,
select an explicit [metadata policy](../../README.md#metadata-policies-during-conversion).
Check the transfer plan for skipped profiles and verify playback separately.

## What was measured

The [matrix](2026-12-22-metadata-roundtrip.tsv) records 178 forward
conversions after the ICC fix with Go 1.27.4 on Linux/amd64, using the
default build. Of these, 149 yielded outputs with readable metadata,
17 were rejected by strict validation with no output bytes, and 12 wrote
formats without a registered metadata reader. Another 72 conversions
returned photo outputs to their source format.

The [script](../../scripts/metadata-roundtrip.go) reads source metadata from
encoded bytes and independently decodes pixels. It calls
`decoded.EncodeBytes` for explicit policies and `picsetgo.EncodeBytes` for
the default. It reads the resulting bytes with the target adapter, compares
ordered value lists at global and frame scope, and checks the proposed patch
against the result. A return conversion starts with freshly decoded output
pixels and metadata. No source tags are supplied to the return encoder.

This audit measures the library's own readers and writers. It covers the
listed samples, with no external reader comparison, pixel quality assessment
or claim that native metadata blocks survived byte for byte.

## Photo formats

The test crossed AVIF, JP2, JPEG, PNG, TIFF and WebP in every ordered pair,
including same-format exports, with both `preserve` and `strict`. Each
source had 69 common normalized keys including UTF-8 text, ordered lists,
custom values with repeated names, rights, GPS, body and lens serials,
capture settings and resolution. PNG also had `pixelsPerMeter`.

- All 69 common keys and their values survived each forward conversion.
  Each result reported 300 × 150 DPI. Entering or leaving PNG added or
  removed its redundant density key. All 72 return results matched the
  full original field set, including that key for PNG sources.
- Separate JPEG samples stored five fields each in EXIF and IPTC. The
  script verified the source standard. All 12 strict exports preserved
  the five normalized fields. The destination can store them in XMP.
- Without a metadata policy, exporting the tagged PNG to the six formats
  retained none of the descriptive, rights, GPS or camera fields. TIFF
  wrote its own 72 × 72 DPI. The matching resolution unit alone counted
  as equal.

### Limits of strict conversion

[PlanConversion](../../metadata/conversion.go) checks the selected
`Fields`, `FrameFields` and embedded ICC profile. [EncodeBytes](../../metadata/decoded/encode.go)
applies the resulting patch and calls the destination ICC writer when
`CopyICC` is set. Other metadata can disappear even if `Skipped` is empty.

| Input and destination | Observed result |
| --- | --- |
| PNG with a title and a 588-byte RGB ICC profile to all six photo formats | AVIF, JPEG, PNG, TIFF and WebP retained both the title and the exact profile under both policies. JP2 lacks an ICC writer. Only `preserve` produced a JP2, with the title intact and `iccProfile` in `Skipped`. |
| Four-frame GIF with a comment and three plays to PNG | Both policies retained the comment and produced a still. GIF to GIF preserved all four delays and the loop count. |
| Same GIF to IFF ANIM | The comment survived. Delays of 20, 50, 90 and 170 ms became approximately 16.67, 50, 100 and 166.67 ms on the 60 Hz time base. The GIF loop count had no counterpart. |
| ANIM with outer and frame-local titles | ANIM to ANIM retained both scopes and frame durations. PNG retained only the outer title. GIF retained neither. Strict conversion rejected both cross-format cases. |
| PNG with orientation, gamma and color space | All six targets reported all three keys as skipped under `preserve`. All six strict conversions failed. The policy leaves these declarations to the pixel encoder. |
| PNG with two titles, two comments and two authors | PNG kept all values. JPEG kept both authors and comments. The other four targets kept both authors. Unsupported lists were skipped as a whole, causing five strict rejections. |
| Nikon D2H NEF to JPEG, PNG and TIFF | Of 19 fields, 17 were identical. Exposure time changed from `0.002` to the equivalent `1/500`. Orientation was skipped, causing three strict rejections. Neither of the two stored previews was listed in the outputs. The RAW decoder uses the embedded preview as the image. |

The PNG to JPEG policy checks also showed that `privacy` kept the title,
copyright and density without the sample's GPS or serials. It reconstructed
299.9994 × 150.0124 DPI from integer pixels per meter. The `technical`
policy used the precise resolution tags. The remaining patch difference
for `privacy` was decimal formatting of the vertical value
(`150.01239999999999` versus `150.0124`). The three exposure-time differences
above account for the other patch differences.

## Coverage of all 28 export keys

The `exports` sample used seven ASCII text keys and a density of
6000 × 3000 pixels per meter. Each conversion used `preserve`.

| Export keys | Metadata observed after conversion |
| --- | --- |
| PNG | All eight keys |
| AVIF, JP2, JPEG, TIFF, WebP | All seven text keys and equivalent 152.4 × 76.2 DPI |
| ILBM, ANIM | Title, author, copyright and comment. Absolute density became a 1:2 pixel aspect ratio and the plan reported the loss of scale. |
| GIF, OpenEXR, Radiance, XYZE | Comment only |
| KTX2 | Software only, plus an encoder orientation declaration |
| J2K, TIM, TPL | None of the eight source keys |
| AmigaIcon, Art Studio, BMP, Doodle, Farbfeld, ICNS, ICO, Koala, OpenRaster, QOI, Sixel, XBM | No metadata reader. All eight keys were skipped with an empty patch. The output bytes were not independently inspected for tags. |

## Recommended follow-up

1. Report omitted embedded previews and changed playback separately from
   skipped fields.
2. Include the frame index in skipped-field diagnostics. ANIM to GIF
   currently reports `title` twice, leaving the two scopes ambiguous.
3. If exact density matters under `privacy`, use the matching precise
   resolution tags when both density representations agree.

## Reproduce

Run from the module root. The script uses checked-in fixtures and in-memory
images. The TSV contains field names, counts, timing and density information.

```sh
go run ./scripts/metadata-roundtrip.go > /tmp/metadata-roundtrip.tsv
diff -u docs/verification/2026-12-22-metadata-roundtrip.tsv /tmp/metadata-roundtrip.tsv
```

Each row describes one forward conversion. `equal` counts exact field
matches, including value order. `missing`, `changed` and `added` compare
all normalized fields, including deliberate policy exclusions. `skipped`
comes from the transfer plan and can include `iccProfile`. The `icc` column
compares the profile bytes directly. `patch_diff` compares the planned values
with readback before numeric interpretation. `return_diff` compares the
original and final fields after both legs. Empty lists mean no differences.
A dash marks an inapplicable or unmeasured result. Playback shows frame
delays in milliseconds followed by total plays, with `?` for unspecified
and `0` for infinite.
