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

The [field matrix](2026-12-22-metadata-coverage.tsv) covers 71 global
JPEG fields across 11 format keys and 23 combinations of format and writer
preference. Of 1,633 initial writes, 1,622 succeeded. All successful cases
read back, accepted a replacement value and removed the field. The other
11 returned `metadata.ErrUnsupported`.

| JPEG preference | EXIF | IPTC/IIM | XMP | JPEG COM | Rejected fields |
|---|---:|---:|---:|---:|---|
| Default | 0 | 0 | 70 | 1 | None |
| XMP | 0 | 0 | 71 | 0 | None |
| EXIF | 39 | 0 | 30 | 0 | `keywords`, `title` |
| IPTC | 0 | 16 | 53 | 1 | `software` |

These are counts of normalized fields. One field can produce several
physical tags. For example, EXIF latitude includes a hemisphere reference.
The [native tag table](2026-12-22-metadata-tags.tsv) lists the paths
Exiv2 found in 126 JPEGs where the requested standard was used. A dash
means no direct output for that standard in this test. Structural pointers
and the IIM record version are omitted.

Seven XMP fields use the PicSetGo namespace — `creator`, `subject`,
`copyrightYear`, `softwareVersion`, `organization`, `custom` and
`projectName`. For the Dublin Core properties `dc:creator` and
`dc:subject`, use `authors` and `keywords` respectively.

### Format differences

- WebP with EXIF and TIFF with native TIFF tags reject `keywords` and
  `title` like JPEG with EXIF. AVIF, HEIC, HEIF, JP2 and JPEG XL with
  EXIF store both in XMP. Each of these five writes 39 fields in EXIF
  and 32 in XMP.
- The [PSD adapter](../../metadata/psd/adapter.go) declares `copyright`
  and `software` read-only. Both preferences reject them. Its IPTC
  preference writes 15 fields in IIM and 54 in XMP.
- PNG writes seven native fields, 63 in XMP and `licenseURL` in both.
  TIFF keeps three resolution fields in TIFF by default. JPEG XR with
  the JXR preference writes eight fields in native tags and 63 in XMP.

The matrix records the source reported by `FieldSources`. A plus joins
multiple sources. A trailing `*` means appending a second value worked,
and a trailing `-` means the writer rejected the append. There were 178
successful appends and 110 rejections across the fields marked
`Multiple` in the [catalog](../../metadata/catalog.go). Other fields
were tested with one value at a time. In JPEG, XMP accepted appends to
eight fields. IIM accepted them for `authors`, `category` and `keywords`.

## What independent files reveal

The [input probes](2026-12-22-metadata-probes.tsv) cover 59 selected
JPEG tags. Thirteen appeared in normalized fields with the expected value,
including XMP aliases for body and lens metadata. **46 had no normalized
read result and no matching native tag in the output table.** These
are specific gaps in the tested API. They do not measure a percentage
of the full standards.

| Family | Probed | Unmapped | Examples |
|---|---:|---:|---|
| EXIF | 22 | 20 | Digitization time, subseconds, camera owner, lens specification, GPS date, time and speed |
| IPTC/IIM | 15 | 13 | Creation date and time, country code, instructions, byline title, writer, program and version |
| XMP | 22 | 13 | Photoshop creation date, country code, instructions, metadata date, instance ID, rights marking |

All 59 target values survived an unrelated edit in the same packet,
including `CameraOwnerName` and `GPSTimeStamp`. The absence of a
normalized field therefore gives no assurance that a file lacks that
information. This exercise did not test sanitization or preservation
through conversion.

### Next priorities after the sublocation fix

1. **Capture and digitization times.** Map EXIF `DateTimeDigitized`,
   its offset and the three subsecond tags. The XMP equivalent already
   populates `digitizedAt`. Keep date, offset and precision associated
   with the correct event. See the [EXIF tag reference](https://exiv2.org/tags.html).
2. **Editorial exchange.** Cover IIM date and time together with
   `photoshop:DateCreated`, then country code and instructions in both
   standards. Keep image creation distinct from file creation and
   metadata modification. See the [IPTC mappings](https://www.iptc.org/std/photometadata/specification/IPTC-PhotoMetadata-2025.1.html)
   and [Adobe XMP Basic properties](https://developer.adobe.com/xmp/docs/xmp-namespaces/xmp/).
3. **Selective removal.** Include owner and GPS time and speed fields in
   detection, editing and removal tests. Verify the resulting native
   tags with a second reader.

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
