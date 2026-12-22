# EXIF, IPTC/IIM and XMP field coverage, 2026-12-22

**Sublocation now round-trips at the image level.** At the initial
baseline (`df45dc8`), PicSetGo wrote `locationDescription` inside
`CreatorContactInfo`. The updated [XMP writer](../../metadata/internal/packet/xmp.go)
uses the top-level `Iptc4xmpCore:Location` specified by the
[IPTC Photo Metadata Standard, §7.24](https://www.iptc.org/std/photometadata/specification/IPTC-PhotoMetadata-2025.1.html).
The reader still accepts the old nested property. Editing it moves the
location to the image and preserves the other contact fields. The tables
below reflect the updated implementation.

## What PicSetGo writes

The [field matrix](2026-12-22-metadata-coverage.tsv) covers 107 global
JPEG fields across 11 format keys and 23 combinations of format and writer
preference. Of 2,461 initial writes, 2,451 succeeded. All successful cases
read back, accepted a replacement value and removed the field. The other
10 returned `metadata.ErrUnsupported`.

| JPEG preference | EXIF | IPTC/IIM | XMP | JPEG COM | Rejected fields |
|---|---:|---:|---:|---:|---|
| Default | 0 | 0 | 106 | 1 | None |
| XMP | 0 | 0 | 107 | 0 | None |
| EXIF | 59 | 0 | 46 | 0 | `keywords`, `title` |
| IPTC | 0 | 29 | 77 | 1 | None |

These are counts of normalized fields. One field can produce several
physical tags. For example, EXIF latitude includes a hemisphere reference.
The [native tag table](2026-12-22-metadata-tags.tsv) lists the paths
Exiv2 found in 195 JPEGs where the requested standard was used. A dash
means no direct output for that standard in this test. Structural pointers
and the IIM record version are omitted.

The PicSetGo XMP namespace stores `creator`, `subject`, `copyrightYear`,
`softwareVersion`, `organization`, `custom`, `projectName`, `digitizationDate`
and `digitizationTime`. For the Dublin Core properties `dc:creator` and
`dc:subject`, use `authors` and `keywords` respectively.

When stored alone, `gpsDateStamp`, `timeCreated` and the three subsecond
fields also use the PicSetGo namespace. Paired values can use the
corresponding XMP timestamp.

### Format differences

- WebP with EXIF and TIFF with native TIFF tags reject `keywords` and
  `title` like JPEG with EXIF. AVIF, HEIC, HEIF, JP2 and JPEG XL with
  EXIF store both in XMP. Each of these five writes 59 fields in EXIF
  and 48 in XMP.
- The [PSD adapter](../../metadata/psd/adapter.go) declares `copyright`
  and `software` read-only. Both preferences reject them. Its IPTC
  preference writes 27 fields in IIM and 78 in XMP.
- PNG writes seven native fields, 99 in XMP and `licenseURL` in both.
  TIFF keeps three resolution fields in TIFF by default. JPEG XR with
  the JXR preference writes eight fields in native tags and 99 in XMP.

The matrix records the source reported by `FieldSources`. A plus joins
multiple sources. A trailing `*` means appending a second value worked,
and a trailing `-` means the writer rejected the append. There were 205
successful appends and 153 rejections across the fields marked
`Multiple` in the [catalog](../../metadata/catalog.go). Other fields
were tested with one value at a time. In JPEG, XMP accepted appends to
nine fields. IIM accepted them for `authors`, `bylineTitle`, `captionWriter`,
`category`, `keywords` and `subjectCode`.

## What independent files reveal

The [input probes](2026-12-22-metadata-probes.tsv) cover 59 selected
JPEG tags. **All 59 produced normalized fields with the expected values.**
At the initial baseline, 46 of these tags lacked a normalized mapping.
This sample includes independent XMP aliases for body and lens metadata.
It does not measure a percentage of the full standards.

| Family | Probed | Unmapped | Examples |
|---|---:|---:|---|
| EXIF | 22 | 0 | Digitization time, subseconds, camera owner, lens specification, GPS date, time and speed |
| IPTC/IIM | 15 | 0 | Creation date and time, country code, instructions, byline title, writer, program and version |
| XMP | 22 | 0 | Photoshop creation date, country code, instructions, metadata date, instance ID, rights marking |

All 59 target values survived an unrelated edit in the same packet,
including `CameraOwnerName` and `GPSTimeStamp`. The preservation probes
cover same-file edits only.

### EXIF follow-up

All 20 previously missing EXIF probes now have native mappings. The
[EXIF tag reference](https://exiv2.org/tags.html) describes the separate
clocks. The [Adobe XMP EXIF reference](https://developer.adobe.com/xmp/docs/xmp-namespaces/exif/)
describes the combined GPS timestamp. Independent checks of 18 JPEG samples
confirmed removal of owner, GPS and time component tags using
`-remove-personal-data` or `-remove-gps`. These checks inspected active tags.

### Editorial follow-up

The [IPTC Photo Metadata Standard](https://www.iptc.org/std/photometadata/specification/IPTC-PhotoMetadata-2025.1.html)
and [IIM dataset reference](https://exiv2.org/iptc.html) describe the
editorial mappings and native limits. PicSetGo separates the content
creation date and time from the file creation and metadata modification
timestamps. The tests exercise an offset of `-03:30`, independent date and
time edits, repeatable IIM writers and byline titles, and preservation of
structured subject references. JPEG and PSD keep newly added time
components with existing dates. Cross-format conversion skips the source
`dc:format` declaration.

## Method and reproduction

The baseline was `df45dc8` on Linux/amd64 with Go 1.27.4. The
[Go audit](../../scripts/metadata-coverage.go) starts each field on a fresh
copy of a fixture and uses short ASCII values. It checks ordered values
and their reported sources after setting a field, after replacing it
with the default writer and after removal. Append tests branch from the
first write. `dpi` expands to three resolution fields and is excluded.
The generic HEIF fixture uses the HEIC sample with adjusted file brands.
Camera RAW is read-only and outside the write matrix. The results are
specific to these inputs and exclude batch conflicts, frames, arbitrary
native blocks, character limits and malformed data.

The optional [external check](../../scripts/metadata-exiv2.py) uses
Python 3 with GExiv2 0.14.3 (`libgexiv2.so.2`) and Exiv2 0.28.5.
It lists nonempty output tags. For the reverse test it takes only the
tag and value columns of the saved probes. GExiv2 writes each tag with
a control field in an otherwise untagged JPEG and reopens it to check
the value. The CLI reports normalized fields, then edits the EXIF artist
or the IIM or XMP title. GExiv2 checks the control change and compares
the original target value. A dash in `normalized` means the CLI reported
only the control. Preservation compares tag values, without imposing
byte-for-byte packet identity.

Run from the module root. The Go audit prints rejected writes to stderr.

```sh
work=$(mktemp -d)
ref=docs/verification/2026-12-22-metadata
go run ./scripts/metadata-coverage.go -samples "$work/jpeg" > "$work/coverage.tsv"
diff -u "$ref-coverage.tsv" "$work/coverage.tsv"

go build -o "$work/picsetgo" ./cmd/picsetgo
python3 scripts/metadata-exiv2.py "$work/picsetgo" "$work/jpeg" < "$ref-probes.tsv"
diff -u "$ref-tags.tsv" "$work/jpeg/tags.tsv"
diff -u "$ref-probes.tsv" "$work/jpeg/probes.tsv"
```

## Transfers between photo adapters

The [transfer matrix](2026-12-22-metadata-transfer.tsv) checks 107 global
fields on 11 source formats with the default writer. PSD cannot set
`copyright` or `software`, leaving 1,175 readable source cases. Each row
tests that field against all 11 destinations, including the source format.

Of 12,925 transfers, 12,553 retained the exact normalized value. All 372
skips were explicit and also failed strict planning with an empty patch.

| Reason | Cases |
| --- | ---: |
| The pixel encoder controls orientation and color space | 242 |
| The source media type belongs to a different format | 110 |
| PSD exposes copyright and software as read-only | 20 |

Run `go run ./scripts/metadata-coverage.go -transfer` to reproduce the table.
Each test reads a tagged source, plans a single-field custom transfer, applies
the patch to a separate destination fixture and reopens it. This measures
metadata adapters independently of pixel encoding. It does not cover batches,
all native tags or arbitrary input values. The [conversion audit](2026-12-22-metadata-roundtrip.md)
covers the pixel encoder path, including ICC profiles and playback.
