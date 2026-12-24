# MPO (Multi-Picture Object)

[Documentation](../README.md) · [Format support](README.md) · [Collections](../collections.md)

<!-- formats: mpo -->

PicSetGo reads JPEG images listed in an MPF index inside an MPO file
(`.mpo`). The default image is the first entry. For a stereo pair, use
indices 0 and 1 to open the two views. The indices follow the file's order.
They do not assign an eye to either view.

```sh
picsetgo -collection stereo.mpo
picsetgo -entry 0 -o view-0.png stereo.mpo
picsetgo -entry 1 -o view-1.png stereo.mpo
picsetgo -entry 1 -metadata-json stereo.mpo
picsetgo -export-all -format png -o views.zip stereo.mpo
```

## Selecting a view

Import `formats/all` for the bundled codecs and metadata registry. The
`formats/mpo` package provides the decoder separately. A selective CLI or
WebAssembly build can include it with `FORMATS=mpo`.

```go
c, err := picsetgo.OpenCollection("stereo.mpo")
if err != nil {
    return err
}
defer c.Close()
for _, entry := range c.Entries() {
    m, err := c.Metadata(entry.Index)
    if err != nil {
        return err
    }
    fmt.Println(entry.Index, entry.Name, entry.Width, entry.Height, m.MPF)
}
```

Each JPEG appears as a `page`. Use `c.Decode(i)` for stored pixels or
`c.DecodeOriented(i)` for that view's EXIF orientation. Only the selected
view is decoded. Views may have different dimensions. `Identify` examines
the file contents. A short signature alone may identify only JPEG.

## Metadata and limits

The read-only `metadata/mpo.Adapter{Page: i}` reads the selected JPEG's
EXIF, XMP, IPTC, comments and ICC profile. `PageIndex` is zero-based and
`PageCount` covers the entire index. `MPF` reports the byte offset, size,
numeric image type, representative status and dependency flags and numbers.
Where present, the MP Attribute IFD supplies the individual image number,
base viewpoint number, convergence angle, baseline length and vertical
divergence. These values come from the selected JPEG.
The offset is relative to the file start. MPF dependency numbers start at
one, with zero indicating no reference. `Variant` names the image type,
for example `Disparity` for a stereo view. The primary JPEG's original
MPF segment is available in its native metadata blocks.

The reader accepts both TIFF byte orders and padding between JPEGs. Invalid
ranges, overlapping images and unsupported picture encodings are rejected.
[Ultra HDR JPEG](jpeg.md#ultra-hdr) also uses MPF in some files and retains
the `jpeg` format key. MPO export and in-place metadata editing are unavailable.
