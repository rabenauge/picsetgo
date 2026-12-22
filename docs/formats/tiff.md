# TIFF

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: tiff -->

| Operation | Support |
| --- | --- |
| Input | TIFF decoder for `.tif`/`.tiff` images, by [`golang.org/x/image/tiff`](https://pkg.go.dev/golang.org/x/image/tiff), preserving 8/16-bit channels and alpha |
| Output | TIFF (`.tif`, `.tiff`), with lossless compression and 16-bit channels |
| Image collections | Each main directory in a classic TIFF is a page. Use `picsetgo -entry 1 -o page.png scan.tiff` for the second page. See [entry selection](../collections.md). |

## Writing

```sh
picsetgo -o archive.tiff source.png
```

TIFF writes one image with lossless Deflate compression, supporting 8- or
16-bit channels and alpha. Pass `*tiff.EncodeOptions` with `Uncompressed: true`
to write an uncompressed TIFF from Go.

## Reading and limitations

The TIFF decoder uses `golang.org/x/image/tiff` for classic little- and
big-endian TIFF files. Supported color models and compression methods follow
that library. The first directory is normalized when older scanners store
its tags out of order. For a single uncompressed strip with no byte-count tag,
the decoder derives the exact raster length only when the required layout fields
are present and the bytes fit in the file. `picsetgo.Decode` returns the first page.
Use [the collection API](../collections.md) to select other pages.
BigTIFF supports [metadata operations](#metadata) only. The pixel decoder
leaves orientation unchanged by default. See [EXIF display orientation](../previews.md#exif-display-orientation) for previews and exports. PNG export preserves decoded 16-bit channels and alpha.

For seekable TIFF files, the standard decoder uses random access to read the directories
and raster data needed for the first page. Forward-only inputs and files
requiring the legacy directory repairs use buffered decoding.

Image dimensions are checked before raster decoding. In addition to the shared
pixel limit, a conservative eight bytes per pixel must fit the 512 MiB buffer
limit, including when the source uses fewer bytes per pixel.

## Metadata

TIFF defaults to the first page. Register `tiff.Adapter{Page: 1}` to read or edit
the second page. The result includes its zero-based `PageIndex`, the total
`PageCount` in the main directory chain and the selected page's dimensions.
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
