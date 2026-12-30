# Metadata fields

[Documentation](../README.md) · [Metadata](README.md)

## How fields map to native tags

Use the normalized key in Go patches, CLI edits and [JSON sidecars](sidecars.md).
The first seven fields below are the default selection for `MapToFormat`
and `-copy-metadata`. A dash means PicSetGo has no mapping in that column.

| Field | IFF chunk | EXIF tag | XMP property | PNG text keyword |
| --- | --- | --- | --- | --- |
| `title` | `NAME` | — | `dc:title` | `Title` |
| `authors` | `AUTH` | `Artist` | `dc:creator` | `Author` |
| `copyright` | `(c) ` | `Copyright` | `dc:rights` | `Copyright` |
| `description` | — | `ImageDescription` | `dc:description` | `Description` |
| `comments` | `ANNO` | `UserComment` | `exif:UserComment` | `Comment` |
| `keywords` | — | — | `dc:subject` | `Keywords` |
| `software` | — | `Software` | `xmp:CreatorTool` | `Software` |
| `licenseURL` | — | — | `xmpRights:WebStatement` | `LicenseURL` |

An embedded title is independent of the filename. A field can occur in
several packets. See [source selection](reading.md#metadata-sources-and-conflicts)
and [adapter restrictions](adapters.md) before choosing a storage standard.

## Print resolution

Use `dpi=300` for both axes or `dpi=300:150` for separate horizontal and
vertical densities. For [DCX documents](../formats/dcx.md), each value must
be an integer from 1 to 65535. This command edits the second page and
preserves the encoded image data on every page.

```sh
picsetgo -entry 1 -set-metadata dpi=300:150 -o edited.dcx scan.dcx
```

Use `-remove-metadata dpi` to clear both values. DCX supports these edits
on existing documents. It is unavailable as an image export format.

## Comments and rights statements

```sh
picsetgo -set-metadata "comments=North Sea" -set-metadata "licenseURL=https://example.org/rights" -o noted.png photo.png
picsetgo -remove-comments -o shared.png noted.png
```

`comments` maps to IFF ANNO, JPEG COM, PNG Comment, EXIF UserComment and
[XMP exif:UserComment](https://developer.adobe.com/xmp/docs/xmp-namespaces/exif/).
JPEG prefers COM, then XMP, then EXIF. PNG prefers unlocalized text, then
XMP, then EXIF. Edits synchronize recognized copies. JPEG COM and PNG text
can hold multiple comments. An existing EXIF or XMP copy limits the edit to
one value. An incompatible edit fails before the file is replaced.

EXIF reads ASCII, JIS X 0208 and UTF-16. The JIS decoder uses
`golang.org/x/text` ([license](../licenses/x-text-LICENSE)).
New EXIF text uses ASCII when possible, otherwise UTF-16 in TIFF byte order
with a byte order mark. The encoded value is limited to 65,535 bytes,
including the encoding identifier. The container can impose a smaller limit.
Unknown encodings stay opaque. XMP edits update `x-default` and preserve
translations. Use `-remove-comments` to clear all translations and old
comment data during privacy cleanup.

In PNG, setting `licenseURL` writes both the custom `LicenseURL` keyword
in UTF-8 iTXt and the XMP `xmpRights:WebStatement` property. The first
unlocalized keyword wins on read. Removing the field clears both copies.
`-remove-comments` keeps the rights statement. `-remove-personal-data`
also removes it.

## Additional descriptive fields

`Metadata.Descriptive` and the JSON `descriptive` object group the global
description, rights, identifiers and dates. Lists retain source order.
The `fields` map remains the source for exact strings, including explicitly
empty values and the original order of custom pairs. A missing rating and
a numeric rating of zero are distinct.

These keys work with XMP-capable adapters. Use `-set-metadata "rating=4.5"`
or `-add-metadata "category=Travel"` to edit them. A repeated field accepts
`-add-metadata` as well as replacement and removal.

| Fields | Values |
|---|---|
| `rating`, `label` | A rating of -1 means rejected, 0 means unrated, and values up to 5 can include fractions. Labels are text. |
| `category`, `categoryCode`, `language` | Repeated category names, a separate one-to-three character ASCII code and repeated language tags such as `de-DE`. |
| `custom` | Repeated `name=value` entries in the PicSetGo XMP sequence `Custom`. Names must be nonblank and contain no control characters or equals sign. Values may be empty or contain equals signs. |
| `modifiedAt` | Modification time in `YYYY:MM:DD HH:MM:SS` form, also included by the descriptive conversion policy. |
| `subtitle`, `source`, `credit` | Headline, source and credit line. |
| `contributor`, `publisher` | Repeated names. |
| `bylineTitle`, `captionWriter` | Author position and caption writer. IIM allows repeated values. Photoshop XMP stores one of each. |
| `dateCreated`, `timeCreated` | Content creation date (`YYYY-MM-DD`) and time (`HH:MM:SS±HH:MM`). XMP combines the two in `photoshop:DateCreated`. |
| `digitizationDate`, `digitizationTime` | Separate IIM components in the same syntax. XMP preserves these in the PicSetGo namespace independently of `digitizedAt`. |
| `countryCode`, `instructions`, `transmissionReference` | Three uppercase country code letters, editorial instructions and job reference. |
| `intellectualGenre`, `urgency`, `subjectCode` | Genre, a single priority digit and repeatable eight-digit IPTC subject codes. |
| `metadataDate`, `instanceID`, `identifier`, `rightsMarked` | RFC 3339 metadata timestamp, XMP instance ID, Dublin Core identifier and rights marker (`True` or `False`). |
| `dcFormat` | Dublin Core format declaration. Conversion to a different format skips the source declaration. |
| `contact`, `website` | Work email and URL in the IPTC creator contact structure. |
| `documentID`, `imageID`, `createdAt`, `digitizedAt` | Identifiers and RFC 3339 timestamps such as `2026-06-01T10:00:00+02:00`. |
| `creator`, `subject`, `copyrightYear`, `softwareVersion`, `organization`, `projectName` | PicSetGo XMP extension fields. The year takes four digits from 0001 to 9999. |

The mappings use [Dublin Core](https://developer.adobe.com/xmp/docs/xmp-namespaces/dc/),
[XMP Basic](https://developer.adobe.com/xmp/docs/xmp-namespaces/xmp/),
[Photoshop](https://developer.adobe.com/xmp/docs/xmp-namespaces/photoshop/)
and [IPTC contact info](https://exiv2.org/tags-xmp-iptc.html).
The extension namespace is `https://github.com/rabenauge/picsetgo/ns/1.0/`.
Other programs may ignore these extension properties. The existing `authors` and
`keywords` keys keep their `dc:creator` and `dc:subject` mappings.
JPEG and Photoshop also update mapped [IPTC/IIM datasets](https://exiv2.org/iptc.html)
for categories, headline, source, credit, contact, language, editorial fields
and program information. Each existing copy must fit its native limits.
The [field coverage report](../verification/2026-12-22-metadata-coverage.md)
lists the tested storage paths for each field.

Set the entire custom list with `-set-metadata`, append entries with
`-add-metadata` and clear the list with `-remove-metadata custom`. Go callers
can read all values of one key via `m.Descriptive.Custom["project"]` when
`m.Descriptive` is present. Personal data removal clears this entire list.

```sh
picsetgo -set-metadata "custom=project=Coast" -add-metadata "custom=project=Water" -o tagged.jpg photo.jpg
picsetgo -copy-metadata tagged.jpg -metadata-fields custom -o tagged.png target.png
```

## Photo and rights fields

The same keys work in `Metadata.Fields`, CLI edits and custom conversion
policies. JSON also includes typed `camera`, `gps`, `location`, `technical` and `rights`
sections when available. Missing coordinates and an absent flash flag are
distinct from a measured zero.

| Group | Keys and values |
|---|---|
| Equipment | `cameraMake`, `cameraModel`, `cameraSerial`, `lensMake`, `lensModel`, `lensSerial` |
| Exposure | `iso`, `fNumber`, `exposureTime` in seconds (for example `1/125`), `exposureCompensation` in EV (for example `-1/3`) |
| Optics | `focalLength` and `focalLength35mm` in mm. `focusDistance` is the EXIF subject distance in meters or `infinity`. |
| Settings | `whiteBalance` (0 auto, 1 manual), `exposureProgram` (0–8), `meteringMode` (0–6 or 255) and `flash` (7-bit EXIF mask) |
| Focal plane | `focalPlaneXResolution` and `focalPlaneYResolution` in pixels per `focalPlaneResolutionUnit` (1 unspecified, 2 inch, 3 cm, 4 mm, 5 µm) |
| Capture ID | `imageID` also appears as `camera.captureID`. Native EXIF writes require 32 hexadecimal digits. |
| Place | `country`, `region`, `city` and `locationDescription` (sublocation). `-remove-gps` also removes these names. |
| Time | `dateTimeOriginal`, `modifiedAt` and local `digitizedAt` use `YYYY:MM:DD HH:MM:SS`. With a known offset, `digitizedAt` also supports RFC 3339. |
| Time components | `offsetTimeOriginal`, `offsetTime`, `offsetTimeDigitized` use signed offsets such as `+02:00`. `subSecTimeOriginal`, `subSecTime`, `subSecTimeDigitized` preserve digits such as `007`. |
| Additional EXIF | `cameraOwnerName`, `lensSpecification` (four fractions such as `24/1 70/1 28/10 40/10`), `digitalZoomRatio` and the EXIF codes `lightSource`, `exposureMode`, `sceneCaptureType`, `contrast`, `saturation`, `sharpness`. |
| GPS log | `gpsDateStamp` (`YYYY:MM:DD`) and `gpsTimeStamp` (`HH:MM:SS` with optional fractions) are UTC. `gpsSpeedRef` selects km/h (`K`), mph (`M`) or knots (`N`) for `gpsSpeed`. `gpsMapDatum` names the geodetic datum. |
| Position | `gpsLatitude` and `gpsLongitude` in decimal degrees, south and west negative. `gpsAltitude` in meters. `gpsDirection` in degrees from 0 up to 360 exclusive. `gpsDirectionRef` is `T` or `M`. |
| Image | `xResolution`, `yResolution` and the EXIF codes `resolutionUnit`, `orientation` and `colorSpace`. KTX keeps its own axis syntax for `orientation`. |
| Rights | `rightsHolder` accepts multiple values. `license` maps to the Creative Commons license resource, `licenseURL` to the rights statement and `rightsUsageTerms` to the default language alternative. |

```sh
picsetgo -set-metadata "iso=400" -set-metadata "exposureTime=1/125" -o edited.jpg photo.jpg
picsetgo -set-metadata "exposureCompensation=-1/3" -set-metadata "city=Hamburg" -o tagged.jpg photo.jpg
picsetgo -add-metadata "rightsHolder=Ada" -set-metadata "rightsUsageTerms=Private use" -o licensed.png picture.png
picsetgo -metadata-json edited.jpg
```

JPEG, PNG, WebP, TIFF, PSD/PSB, AVIF, HEIC, HEIF, JPEG XL, JP2 and JPEG XR
use XMP for new photo and rights fields by default. Existing native photo
tags are updated where supported. Native EXIF text must fit its encoding.
Editing orientation changes the display instruction and leaves stored
pixels untouched. For privacy cleanup use the [privacy cleanup options](privacy.md). Ordinary field removal can leave unreferenced bytes behind.

The `camera` view decodes `flashFired` and `flashMode` from `flash`. Mode 0
means unknown, 1 compulsory firing, 2 suppressed and 3 auto. For example,
`flash=25` means auto with the flash fired. Edit or remove the whole mask
with `-set-metadata flash=25` or `-remove-metadata flash`. Infinite subject
distance appears as `focusAtInfinity: true` with the numeric distance omitted.

Place names use [Photoshop XMP](https://exiv2.org/tags-xmp-photoshop.html),
[IPTC Core XMP](https://exiv2.org/tags-xmp-iptc.html) and
[IPTC/IIM](https://exiv2.org/iptc.html) where supported.
The mappings follow the [EXIF tag tables](https://exiv2.org/tags.html),
[EXIF properties in XMP](https://developer.adobe.com/xmp/docs/xmp-namespaces/exif/)
and [XMP rights properties](https://developer.adobe.com/xmp/docs/xmp-namespaces/xmp-rights/).
