# Remove sensitive metadata without re-encoding

[Documentation](../README.md) · [Metadata](README.md)

**Use `-o` to keep the original.** With no output path the CLI replaces
the input after a successful cleanup. Combine privacy flags in a single
command. Run inspection, normal edits and conversions separately.

```sh
picsetgo -remove-gps -remove-camera-serial -remove-lens-serial -o clean.jpg photo.jpg
picsetgo -remove-personal-data -keep-copyright -o public.webp original.webp
picsetgo -strip-metadata -o clean.png original.png
picsetgo -metadata clean.png
```

| CLI flag | Go action in `metadata` | Scope |
|---|---|---|
| `-remove-gps` | `RemoveGPS` | GPS coordinates and recognized location fields, including city, country and GeoTIFF tags. |
| `-remove-camera-serial` | `RemoveCameraSerial` | Body and camera serial identifiers. |
| `-remove-lens-serial` | `RemoveLensSerial` | Lens serial identifiers. |
| `-remove-thumbnails` | `RemoveThumbnails` | Recognized embedded thumbnails and previews. |
| `-remove-history` | `RemoveHistory` | Editing history, document identifiers and modification records. |
| `-remove-comments` | `RemoveComments` | Comment records, including EXIF UserComment and localized PNG comments. |
| `-remove-personal-data` | `RemovePersonalData` | All six actions above plus recognized authors, owners, contact information, descriptions, keywords, capture dates and rights notices. Titles can remain. |
| `-strip-metadata` | `StripMetadata` | Remove optional metadata covered by the adapter. Keep image streams and data needed for playback and color rendering. |
| `-keep-copyright` | `KeepCopyright` | Retain copyright notices with either of the preceding two actions. XMP stripping retains the normalized default notice. |

Cleanup processes repeated packets, including [EXIF directories](https://exiv2.org/Exif2-2.PDF),
[XMP and IPTC fields](https://exiv2.org/conversion.html) and
[Photoshop resources](https://www.adobe.com/devnet-apps/photoshop/fileformatashtml/).
EXIF MakerNotes may contain private copies of several fields. Any removal
action drops that opaque block as a whole. Removing orientation or physical
dimensions can affect how viewers display the unchanged encoded image.

The full build supports JPEG, PNG, WebP, TIFF and BigTIFF (all pages),
PSD and PSB document resources, IFF including ANIM frames, GIF, TGA,
Radiance HDR, OpenEXR, KTX1 and KTX2, JP2, JPEG XL, JPEG XR and still
AVIF, HEIC and HEIF. Camera RAW, raw J2K, DDS and the read-only texture
formats have no privacy writer.
For [Ultra HDR](../formats/jpeg.md#ultra-hdr), cleanup checks both JPEGs
and retains gain map declarations. Ambiguous pairs, nonzero padding and
trailing data are rejected. MPO offers individual view edits only.
Some layouts require an error, including other multi-picture JPEGs, indexed HEIF
sequences, overlapping TIFF ranges and selective edits to extended JPEG
XMP or nested JPEG XR directories. On failure the file helper leaves an
existing destination intact.

**Cleanup cannot guarantee anonymity.** Private blocks, retained profiles,
layer names, free text, notices, filenames and the image itself may reveal
personal information. Inspect the result before sharing. Cleanup does not
securely erase earlier copies on disk.
