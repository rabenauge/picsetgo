# TIFF and BigTIFF

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: tiff -->

| Operation | Support |
| --- | --- |
| Input | TIFF and BigTIFF in either byte order (`.tif`, `.tiff`, `.btf`, `.tf8`, `.btiff`) |
| Output | Classic TIFF (`.tif`, `.tiff`), with lossless compression and 16-bit channels |
| Image collections | One page per main image directory in both variants. See [entry selection](../collections.md). |

## Writing

```sh
picsetgo -o archive.tiff source.png
```

The encoder writes one classic TIFF image with lossless Deflate compression,
supporting 8- or 16-bit channels and alpha. Pass `*tiff.EncodeOptions` with
`Uncompressed: true` to write an uncompressed TIFF from Go.

## Reading and limitations

PicSetGo detects both variants by content under the key `tiff`.
`picsetgo.Decode` reads the first page. Use [the collection API](../collections.md)
or the CLI to select another page. These commands inspect the second page
and convert it to PNG with compatible metadata.

```sh
picsetgo -collection scan.btf
picsetgo -entry 1 -metadata-json scan.btf
picsetgo -entry 1 -metadata-policy preserve -o page.png scan.btf
```

BigTIFF uses 64-bit directory offsets and counts. PicSetGo validates the
selected page's strip or tile ranges and presents its raster tags to
[`golang.org/x/image/tiff`](https://pkg.go.dev/golang.org/x/image/tiff).
Both variants use that library's color models and compression methods.
BigTIFF supports up to 1,048,576 strips or tiles per page. Separate color
planes, sparse blocks and JPEG-compressed tiles or strips are unsupported.
The decoder keeps the stored orientation by default. See
[EXIF display orientation](../previews.md#exif-display-orientation) for
previews and exports. PNG export preserves decoded 16-bit channels and alpha.

The input limit is **512 MiB** in Go and the CLI and **64 MiB** in the
browser, including all pages. The limit also applies to seekable files.
For large single-strip RGBA8 images, the decoder can read raw or Deflate
data directly into the output buffer. This preserves straight or associated
alpha and supports horizontal prediction. Other layouts use the general
TIFF reader.

For a seekable input, first-page decoding reads only the required directory,
tag values and raster data. Forward-only inputs use buffered decoding.

For classic TIFF from older scanners, the decoder sorts out-of-order tags
and can infer a missing byte count for a single uncompressed strip when
the layout is known and the bytes fit in the file. Repairs use buffered input.

Image dimensions are checked before raster decoding. In addition to the shared
pixel limit, a conservative eight bytes per pixel must fit the 512 MiB buffer
limit, including when the source uses fewer bytes per pixel.

## Metadata

The metadata adapter reads both variants independently of pixel decoding.
BigTIFF reports `Variant: "BigTIFF"` and `Technical.FormatVersion: "43"`.
Metadata edits keep the original variant and byte order.

The adapter defaults to the first page. Register `tiff.Adapter{Page: 1}` to read or edit
the second page. The result includes its zero-based `PageIndex`, the total
`PageCount` in the main directory chain and the selected page's dimensions.
`Document` reports that page's dimensions and available print resolution in
pixels per inch. `Document.PageNames` follows main directory order, with
empty strings for missing or unreadable PageName tags. Page names have a
combined 16 MiB inspection limit.

`Previews` lists explicitly marked reduced-resolution images from the main
chain and the selected page's direct SubIFDs. These entries set
`Document.HasThumbnail`. Transparency masks and nested SubIFDs are excluded.
Reduced pages still count toward `PageCount`. When a JPEG interchange stream
has a declared byte range, the entry includes its offset and size.
Reading these declarations leaves pixel validity unknown.

DocumentName, PageName, ICC, IPTC and Photoshop resource tags are available
as raw blocks in `Native`. When ImageDescription contains an OME-XML or ImageJ
stack header, the adapter preserves it as native data and uses XMP for captions
by default. Recognized metadata on the selected page is limited
to 16 MiB. Edits append replacement directories and retain compressed strips,
tiles and private data at their original offsets. A removal drops the active
reference, so previous values can remain in the file. TIFFs with a GDAL
declaration requiring directories before pixel data support reads and byte-exact
no-op updates. See the [BigTIFF design](https://libtiff.gitlab.io/libtiff/specification/bigtiff.html),
[OME-TIFF specification](https://ome-model.readthedocs.io/en/stable/ome-tiff/specification.html)
and [GDAL layout declaration](https://gdal.org/en/stable/drivers/raster/cog.html#header-ghost-area).

See the [metadata adapter reference](../metadata/adapters.md) for field support and editing restrictions.
