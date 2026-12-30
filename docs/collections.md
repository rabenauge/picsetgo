# Image collections

[PicSetGo](../README.md) · [Documentation](README.md)

Open one file, inspect its directory and decode only the entries you need.
The standard `Decode` and `DecodeFile` calls keep their existing selection rules.

```go
import (
    "io"

    "github.com/rabenauge/picsetgo"
    _ "github.com/rabenauge/picsetgo/formats/all"
)

func exportPage(path string, index int, dst io.Writer) error {
    c, err := picsetgo.OpenCollection(path)
    if err != nil {
        return err
    }
    defer c.Close()
    return c.Export(index, dst, "png", nil)
}
```

| Input | Entries in the collection |
| --- | --- |
| Ordinary stills | One `image` |
| [TIFF and BigTIFF](formats/tiff.md), JPEG XR | One `page` per main directory |
| [MPO](formats/mpo.md) | One editable `page` per JPEG view in MPF index order |
| [DCX](formats/dcx.md) | One `page` per embedded PCX image |
| ICO, CUR and ICNS | Individual `icon` renditions, with CUR hotspots |
| GIF, APNG, WebP, ANI and IFF ANIM | Displayed `frame` canvases in playback order. A separate APNG poster is the first `image` |
| [GXT](formats/textures/gxt.md) | Vita textures in directory order, each followed by its smaller mip levels. Indexed images use the palette specified by their texture. |
| [GNF](formats/textures/gnf.md) | Textures in directory order, then each cube face and its mip levels |
| [GTX, XTX and TXTR](formats/textures/nintendo.md) | Each texture in file order followed by its mip levels. TXTR has one texture. |
| [CTPK](formats/textures/3ds.md) | Named 3DS textures in directory order, each followed by its mip levels |
| [BNTX](formats/textures/bntx.md) | Named textures in directory order, then each layer or cube face and its mip levels |
| TPL, DDS, KTX2, Basis and BLP | Base `texture` and available `mipLevel` entries per supported texture |
| OpenRaster | Composite `image`, PNG-backed `layer` entries and an optional thumbnail |
| Krita | Saved image and an optional thumbnail |
| [JPEG](formats/jpeg.md#ultra-hdr) | Primary `image`, EXIF `preview` entries, then the Ultra HDR `gainMap` if present |
| PSD/PSB | Primary `image` and supported embedded `preview` entries |
| Camera RAW | Embedded `preview` images in decoder preference order |
| [XISF](formats/xisf.md) | One `part` per top-level image, named by its optional ID |
| [SER](formats/ser.md) | One `frame` per exposure. Timestamp differences give the interval to the next frame |
| [FITS](formats/fits.md) | One `part` per image or cube plane. `SourceIndex` counts all HDUs, including skipped tables. `Layer` counts planes from zero. |
| Multipart OpenEXR | Named `part` entries. The pixel decoder supports flat parts |

- `OpenCollectionReader` buffers a bounded stream and leaves it open.
  `OpenCollectionBytes` borrows the bytes. Keep them unchanged until all
  views are closed and reads have finished. `OpenCollection` closes the
  file after buffering. The index holds up to 65,535 entries.
- `Len()`, `Entries()` and `Info(i)` expose descriptors without pixel decoding.
  Zero dimensions mean unknown. Select by `Index`. `SourceIndex` identifies
  the native page, HDU, texture or playback step. `Level` counts from zero.
  In GNF and BNTX, `Layer` identifies the array layer or cube face, starting at zero.
  `Delay` is in centiseconds. `Ticks / TimeBase` gives the original duration
  in seconds when available.
- `Decode(i)`, `DecodeWithLimits(i, limits)` and `Preview(i, opts)` work
  on one entry. Animation decoding can replay earlier frame data. A preview
  may require the selected raster to fit the decode budget before scaling.
  Invalid indices wrap `ErrEntryIndex`. Closing releases the input and index.
- `DecodeOriented(i)` applies [EXIF display orientation](previews.md#exif-display-orientation)
  to the full entry. For a fitted preview set `PreviewOptions.AutoOrient`.
  Each TIFF page and MPO view uses its own orientation. Dimensions in `Info(i)` stay in
  stored order.
- `GlobalMetadata()` reads the default native metadata, including the first
  directory for paged formats. `Metadata(i)` includes the descriptor,
  selected page, part or texture fields (CTPK, GTX, GXT, GNF, XTX and BNTX) and the individual playback step when present.
  `UpdateMetadata(i, dst, patch)` writes a complete edited copy for supported
  entries. Use `UpdateGlobalMetadata(dst, patch)` for container fields.
  Unsupported edits return an error. The source remains unchanged.
- `formats/all` installs the default metadata registry. For individual
  codec imports, use `view := c.WithMetadataRegistry(r)` with your own
  registry. Without a suitable adapter, inspection returns basic geometry
  and entry information.
- `Export(i, dst, format, options)` encodes one raster. `ExportAll(dst,
  format, options)` streams a ZIP in index order. Discard partial output
  after an error. Both use the normal encoders without implicit metadata transfer.
- `DecoderCapabilities.SupportsCollection` indicates a native
  `CollectionDecoder` implementation. Other decoders use the single-image
  fallback. See the [browser API](wasm.md#image-collections) for JavaScript.

## Select an entry

Use `c.Entries()` to list the available sizes and names. The same index works for [CLI selection](cli.md#list-and-export-collection-entries) and [browser selection](wasm.md#image-collections).

```go
for _, entry := range c.Entries() {
    fmt.Println(entry.Index, entry.Kind, entry.Width, entry.Height, entry.Name)
}
preview, err := c.Preview(index, picsetgo.PreviewOptions{MaxWidth: 320, MaxHeight: 240})
```

## Edit one page

For a multi-page TIFF, the following patch changes the title of the second page. The writer receives a complete TIFF. Reopen the result to inspect it.

```go
patch := metadata.Patch{{
    Op: metadata.Set, Field: metadata.Title, Values: []string{"Page two"},
}}
err := c.UpdateMetadata(1, dst, patch)
```

Use the [metadata package](metadata/api.md) for field names and operations. A collection index selects the displayed entry. A native playback index can differ when a file has a separate poster.

## Embedded images

Use `c.SelectPreview(metadata.PreviewIcon, 32, 32)` for a collection entry
or `c.DecodeEmbedded(metadata.PreviewIcon, 32, 32, limits)` for pixels and
a verified descriptor. The smallest stored area covering both dimensions
wins. If none covers both, the largest wins. Ties keep entry order.
Sizes precede orientation. Zero dimensions and the empty type are wildcards.
Roles are `thumbnail`, `preview`, `icon` and `mipmap`. The main image and
gain maps are excluded. This does not resize or generate a thumbnail.
