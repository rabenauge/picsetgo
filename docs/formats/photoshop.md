# Photoshop PSD and PSB

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: psd -->

| Operation | Support |
| --- | --- |
| Input | Adobe Photoshop saved composite images (`.psd`, `.psb`) |
| Image collections | Entry zero is the saved composite. A supported thumbnail is a separate preview. Layer metadata is readable, but individual layer pixels are unavailable. See [entry selection](../collections.md). |

## Reading a saved composite

PicSetGo reads the full-resolution saved composite in PSD (version 1) and PSB
(version 2). Enable **Maximize Compatibility** in Photoshop when saving a layered
document. `formats/psd` registers the `8BPS` signature with PicSetGo and Go's
`image.Decode` and `image.DecodeConfig`. Importing `formats/all` or
`formats/stdimage` includes the same decoder. Use `make build FORMATS=psd`
for a selective CLI. The browser converter and the Wails image service use the
same registry. CLI and browser metadata report the format as `psd` for both
extensions and give the container version separately.

```sh
picsetgo -o preview.png document.psd
picsetgo -o preview.png document.psb
picsetgo -o image.tiff document.psd
picsetgo -o image.exr hdr.psd
picsetgo -o image.hdr hdr.psd
picsetgo -o image.xyze hdr.psd
picsetgo -info-json document.psd
picsetgo -preview document.psd
```

| Color mode | Bits per channel | Decoded picture |
| --- | --- | --- |
| Bitmap | 1 | Black and white, including partial final bytes in each row |
| Grayscale | 8, 16, 32 | Native integer gray or linear float, with optional transparency |
| Indexed | 8 | Planar 256-entry palette, including a declared transparent index |
| RGB | 8, 16, 32 | Straight RGB with optional transparency, or native linear float |
| CMYK | 8, 16 | Inverted ink channels. Opaque 8-bit output retains CMYK. RGB conversion uses a profile-free approximation |
| Lab | 8, 16 | D50 Lab converted to sRGB, at the input precision |
| Duotone | 8 | Grayscale plate preview with a warning about omitted ink colors and curves |

Raw, PackBits RLE and ZIP work at all supported depths. ZIP prediction works
at 8, 16 and 32 bits. The decoder uses merged-transparency markers, signed layer
counts and alpha identifiers to distinguish transparency from spot or mask
channels. It removes the Photoshop white matte for RGB and grayscale at partial
coverage. At zero coverage the stored color is available, and the original
foreground under the matte is indeterminate.

For HDR, the underlying `*psd.FloatImage` exposes the original samples through
`NativeRGBAFloat32At` and straight scene-linear color through `RGBAFloat32At`.
This retains negative values, highlights above 1 and IEEE non-finite samples.
The standard image view is a 16-bit Reinhard-tonemapped sRGB preview assuming
linear Rec.709 primaries. OpenEXR and Radiance exports use the native HDR path.
RGBE and XYZE have their existing shared-exponent, nonnegative range and alpha
limitations. Embedded ICC profiles are retained as bytes. The decoder reports
when it uses its default color interpretation without applying the profile.

For fast previews use `psd.DecodeThumbnail(r)`. It reads embedded JPEG or
padded RGB/BGR previews (resource IDs 1033 and 1036) and stops before the layer
section. It selects the largest usable candidate and prefers the newer ID at
equal size. Use `errors.Is(err, psd.ErrNoThumbnail)` to decide whether to reopen
or rewind the source and call `psd.Decode` for a full-size fallback. When every embedded preview is invalid, extraction reports a decoding error. A full-size decode requires a usable
composite and a document declaring its absence returns `psd.ErrNoComposite`.

`psd.DecodeMetadata(r)` returns document and resource metadata without decoding
pixels. Available fields include version, dimensions, bit depth, color mode,
channels, compression ID, layer count, transparency and thumbnail information,
DPI, and original ICC, EXIF, XMP and IPTC payloads. `hasRealMergedData` is the
writer's declaration when present. A successful full decode sets `hasComposite`
after reading the raster. Use `psd.DecodeContext(ctx, r)` for a cancellable
composite decode. The reader belongs to the caller. Seekable inputs skip layer
payloads by offset and pipes skip them in bounded chunks.

Native input and the estimated composite working set are each limited to
512 MiB. Further limits include 100 million pixels, 56 channels, 30,000 pixels
per side for PSD and 300,000 for PSB. The browser bridge accepts up to 64 MiB
per input. Optional metadata retention is limited to 16 MiB per document.
An embedded preview is limited to 8 MiB of payload, 4,096 pixels per side and
1,048,576 pixels in total. Across candidate previews the extractor caps work
at 64 attempts, 4,194,304 pixels and 32 MiB of payload. Resource and global
layer tag counts are each limited to 65,536. Multichannel color, editable layers and Photoshop
export are unsupported. Layer extraction, masks, blending and smart objects
are outside the composite importer. See [PSD tests and measurements](../testing.md#photoshop-psd-and-psb).

## Metadata

Use the registry key `"psd"` for both Photoshop variants. A read reports
`Variant` as `"PSD"` or `"PSB"`. `Metadata.Document` includes canvas dimensions,
available print resolution in DPI, saved composite presence and thumbnail
resource presence. `Metadata.Previews` lists thumbnail resources with valid
headers in file order. Each entry describes the original JPEG or padded
RGB/BGR payload, including its byte offset and size. `Valid` stays unset
because inspection skips pixel decoding. A damaged thumbnail header produces
a warning and the resource still counts toward `HasThumbnail`.

`Document.Layers` follows the Layers panel from top to bottom. Groups precede
their children. `Depth` starts at zero and `LayerCount` excludes groups and
hidden section dividers. Each entry gives the Unicode name when present
(otherwise the legacy Mac Roman name), local visibility, opacity from 0 to 1
and the four-byte Photoshop blend key, including any trailing spaces.
Inspection skips channel pixels, masks and effects. It accepts up to 65,536
layer tags and 16 MiB of encoded names, with 64 KiB per name. Malformed or
oversized layer records produce a warning and leave the hierarchy and count
unset. Layer names remain in the file after resource cleanup.

The editable fields are title, description,
authors and keywords. If XMP and IPTC disagree about a field,
the adapter reports a warning and uses the XMP value as the starting point
for edits. It updates existing IPTC digests when the IIM data changes.
An ambiguous source or a stale digest blocks edits that depend on it.
The 16 MiB metadata budget covers XMP, IPTC, embedded ICC profiles and the
Photoshop IPTC digest and resolution record. Other resources, layer and mask data, and the saved
composite pass through byte for byte. [Adobe Photoshop file format specification](https://www.adobe.com/devnet-apps/photoshop/fileformatashtml/)

See the [metadata adapter reference](../metadata/adapters.md) for field support and editing restrictions.
