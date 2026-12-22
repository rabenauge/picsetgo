# Camera RAW previews

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: cameraraw -->

| Operation | Support |
| --- | --- |
| Input | Camera RAW Preview Import for embedded, camera-rendered images and thumbnails |
| Image collections | Preview entries follow decoder preference order. Each uses an embedded camera-rendered image. See [entry selection](../collections.md). |

## Reading embedded previews

PicSetGo opens the largest usable **embedded camera preview** for conversion or display. The camera or DNG writer supplies the color rendering. The Go API can select a smaller stored thumbnail without decompressing the larger image.

| Camera family | Preview layouts |
| --- | --- |
| Adobe DNG, Canon CR2 | Rendered TIFF directories and independently decodable JPEG previews. Sensor strips, CFA/LinearRaw directories and DNG auxiliary images are excluded. |
| Nikon NEF/NRW, Sony ARW/SR2/SRF, Pentax PEF, Olympus ORF, Panasonic RW2, Leica RWL, Samsung SRW, Epson ERF | TIFF previews and verified vendor-specific JPEG fields, including Nikon PreviewIFD, Olympus CameraSettings, Panasonic JpgFromRaw and Epson R-D1 previews. |
| Canon CR3 | Canon THMB, PRVW and a single-sample, single-chunk embedded JPEG still track. Burst and HDR/HEVC track decoding is outside the supported layouts. |
| Fujifilm RAF | JPEG section named in the RAF header and its EXIF JPEG thumbnail when present. |
| Phase One IIQ, Mamiya MEF | Rendered TIFF RGB directories or embedded JPEGs where present. |
| Hasselblad 3FR | Explicit Go import using the `3fr` family hint. Its TIFF layout can also occur in Hasselblad FFF files. |

Detection uses the file contents. A camera name, file extension or ordinary EXIF thumbnail alone is insufficient to identify a TIFF as RAW. Nikon files with verified RAW structure and an ambiguous model can use the explicit `nef` or `nrw` hint. The precise combinations of camera, preview type, dimensions and reference pixels tested are in the [camera fixture manifest](../../testimgs/cameraraw/references.json).

```sh
picsetgo -o preview.png photo.cr3
picsetgo -info-json photo.dng
make build FORMATS=cameraraw
```

For file previews in a Go application, an open file can be passed directly to the decoder. This example selects a stored preview to fit a 256 × 256 display area. The caller can scale the returned image to its final display size.

```go
import "github.com/rabenauge/picsetgo/formats/cameraraw"

preview, err := cameraraw.DecodeThumbnailSize(ctx, file, 256, 256)
```

- `DecodeContext(ctx, r)` returns a `*picsetgo.Image` with the largest valid preview. `DecodeThumbnail(r)` returns the smallest. A damaged candidate may produce a warning and a fallback to another embedded image. Use `errors.Is(err, cameraraw.ErrNoPreview)` to identify a recognized file without a usable preview.
- `DecodeConfig(r)` and `DecodeMetadata(r)` inspect headers without decompressing the raster. Config reports the preferred header's dimensions. A failure later in the compressed pixel data can cause full decode to select a different size. Each call starts at the reader's current position.
- `InspectMetadata(ctx, r, family)` also reports the headers of all available previews and any inspection warnings. Pass an empty family for automatic recognition.
- For an ambiguous camera family, use `DecodeFormat(ctx, r, "3fr")`, `DecodeMetadataFormat(ctx, r, "3fr")`, or `DecodeThumbnailFormat(ctx, r, "3fr", 256, 256)`. A zero-by-zero target on the latter selects the smallest available image.
- `Image.Format` is `cameraraw`. Metadata includes `rawFormat`, `embeddedPreview`, `previewSource` and `previewEncoding`. `sensorWidth/Height` refer to documented sensor values when available. `previewWidth/Height` describe the stored preview. `width/height` and `Bounds()` describe the returned pixels. Available capture fields include camera, lens, ISO, exposure, aperture, focal length and time. Bounded EXIF, ICC, IPTC and XMP blocks use the same keys as PSD.
- Pixel coordinates retain the stored orientation. A Mamiya ZD portrait preview, for example, can already be portrait-shaped while carrying orientation 6. A camera's orientation and its embedded JPEG's orientation can differ. The API exposes `orientation` and, when available, `previewOrientation`. The importer performs no additional rotation, mirroring or ICC transform.
- Native seekable inputs skip sensor payloads. Pipes use the existing bounded buffering path. The file limit is 512 MiB natively and 64 MiB in the browser converter. Go callers can use PicSetGo detection or the format package directly. The package does not register a shared TIFF signature as RAW with Go's `image.Decode`.

## Metadata

The Camera RAW adapter uses the existing Camera RAW importer and its
content detection. It reports the recognized family in `Variant` and
documented sensor dimensions in `Width` and `Height` when available.
`Camera.SensorWidth` and `Camera.SensorHeight` give these dimensions in pixels.
`Camera.SensorResolution` is their product. Preview size and print DPI never
supply sensor dimensions. The RAW adapter is read-only. It uses embedded
XMP and IPTC/IIM to fill missing capture and place fields. The original
timestamp and its recorded UTC offset are separate fields from the same source. `Native` keeps available
packets from the container and the inspected previews with their source.
`Previews` lists the previews whose headers
could be read, largest first, with dimensions, source and orientation when
known. Contiguous previews with unchanged bytes include a container-relative
offset and size. Seekable inputs can skip the sensor data. Register
`cameraraw.Adapter{Family: "3fr"}` when recognition requires a family hint.
See the [supported Camera RAW layouts](#reading-embedded-previews).

See the [metadata adapter reference](../metadata/adapters.md) for field support and editing restrictions.
