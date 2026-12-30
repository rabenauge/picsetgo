# Metadata round trips, 2026-12-22

**All 72 photo round trips recovered the original normalized fields.**
The initial run on `dd75c77` lost the embedded ICC profile in all 12
profile tests without warning. With ICC transfer enabled, all ten exports
to compatible formats retained the profile byte for byte. JP2 reported
the loss under `preserve` and rejected the conversion under `strict`.

Use a metadata edit when the pixels can stay as encoded. For conversions,
select an explicit [metadata policy](../metadata/transfer.md).
Check the transfer plan for skipped fields and playback or preview warnings.

## What was measured

The reference table also includes the later PNG-to-FITS export check.
That row retains title, authors and comments. The later APNG and animated
WebP checks retain the GIF comment, all four delays and three plays.
Both preserve the IFF timeline, default to infinite playback and skip
the frame title. Strict mode rejects the IFF conversions. After adding document and icon readers, the current TSV has 192 forward
checks. Of these, 169 outputs have a metadata reader, 19 strict conversions
are rejected and four outputs have no reader.

The original [matrix](2026-12-22-metadata-roundtrip.tsv) recorded 182 forward
conversions after the ICC, playback and DPI changes with Go 1.27.4 on Linux/amd64, using the
default build. Of these, 156 yielded outputs with readable metadata,
17 were rejected by strict validation with no output bytes, and nine wrote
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
`CopyICC` is set. Preview and playback changes appear in `Warnings`
separately from `Skipped` and do not trigger a strict failure.

| Input and destination | Observed result |
| --- | --- |
| PNG with a title and a 588-byte RGB ICC profile to all six photo formats | AVIF, JPEG, PNG, TIFF and WebP retained both the title and the exact profile under both policies. JP2 lacks an ICC writer. Only `preserve` produced a JP2, with the title intact and `iccProfile` in `Skipped`. |
| Four-frame GIF with a comment and three plays to PNG | Both policies retained the comment and produced a still. GIF to GIF preserved all four delays and the loop count. |
| Same GIF to IFF ANIM | The comment survived. Delays of 20, 50, 90 and 170 ms became approximately 16.67, 50, 100 and 166.67 ms on the 60 Hz time base. The GIF loop count had no counterpart. |
| ANIM with outer and frame-local titles | ANIM to ANIM retained both scopes and frame durations. PNG retained only the outer title. GIF retained neither. Strict conversion rejected both cross-format cases. |
| PNG with orientation, gamma and color space | All six targets reported all three keys as skipped under `preserve`. All six strict conversions failed. The policy leaves these declarations to the pixel encoder. |
| PNG with two titles, two comments and two authors | PNG kept all values. JPEG kept both authors and comments. The other four targets kept both authors. Unsupported lists were skipped as a whole, causing five strict rejections. |
| Nikon D2H NEF to JPEG, PNG and TIFF | Of 19 fields, 17 were identical. Exposure time changed from `0.002` to the equivalent `1/500`. Orientation was skipped, causing three strict rejections. Neither of the two stored previews was listed in the outputs. The RAW decoder uses the embedded preview as the image. |

The PNG to JPEG policy checks showed that `privacy` kept the title,
copyright and exact 300 × 150 DPI without the sample's GPS or serials.
The original run reconstructed 299.9994 × 150.0124 DPI from integer
pixels per meter. Both `privacy` and `technical` now retain the precise
resolution when both axes agree with the rounded PNG density. Only the
three equivalent exposure-time representations above differ from the patch.

## Coverage of all 34 export keys

The `exports` sample used seven ASCII text keys and a density of
6000 × 3000 pixels per meter. Each conversion used `preserve`.

| Export keys | Metadata observed after conversion |
| --- | --- |
| PNG, APNG | All eight keys |
| FITS | Title, author and comment |
| AVIF, JP2, JPEG, TIFF, WebP | All seven text keys and equivalent 152.4 × 76.2 DPI |
| ILBM, ANIM | Title, author, copyright and comment. Absolute density became a 1:2 pixel aspect ratio and the plan reported the loss of scale. |
| GIF, OpenEXR, Radiance, XYZE | Comment only |
| KTX2 | Software only, plus an encoder orientation declaration |
| TGA | Author, comment and software |
| DDS | No source keys. The encoder declares straight alpha and sRGB. |
| BNTX, GNF, J2K, TIM, TPL | None of the eight source keys |
| Art Studio, Doodle, Koala | Read-only screen metadata. All eight source keys were skipped. |
| AmigaIcon, BMP, ICNS, ICO, OpenRaster | Native headers are readable. None of the eight source fields transferred. |
| Farbfeld, QOI, Sixel, XBM | No metadata reader. All eight keys were skipped with an empty patch. The output bytes were not independently inspected for tags. |

## Conversion warnings

- GIF to PNG reports the still image and the omitted loop count. GIF to
  ANIM reports three changed delays, the first at frame zero, and the loss
  of the three-play setting. Neither same-format animation test warned.
- ANIM to GIF reports a change from unspecified playback to infinite
  repetition. Its skipped fields distinguish `title` from `frame[1].title`.
- Each Nikon export reports the drop from two embedded previews to zero.
  The plan records warnings even if a separate field loss rejects an
  export. The CLI prints the warnings on successful conversions.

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
comes from the transfer plan and can include `iccProfile`. The `warnings`
column contains advisory messages from that plan. The `icc` column
compares the profile bytes directly. `patch_diff` compares the planned values
with readback before numeric interpretation. `return_diff` compares the
original and final fields after both legs. Empty lists mean no differences.
A dash marks an inapplicable or unmeasured result. Playback shows frame
delays in milliseconds followed by total plays, with `?` for unspecified
and `0` for infinite.
