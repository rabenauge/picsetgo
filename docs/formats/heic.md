# HEIC and HEIF

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: heic heif -->

| Operation | Support |
| --- | --- |
| Input | HEIC/HEIF primary-image decoder (`.heic`, `.heif`), using libheif (optional native build) |

## Optional HEIC decoding

HEIC uses [libheif](https://github.com/strukturag/libheif) >= 1.16 with a HEVC
decoder plugin. Install the development headers, a C compiler and `pkg-config`,
and enable the native backend with `-tags libheif`. On Debian 13:

```bash
sudo apt install build-essential pkg-config libheif-dev libheif-plugin-libde265
CGO_ENABLED=1 go test -tags libheif ./...
CGO_ENABLED=1 go build -tags libheif -o picsetgo ./cmd/picsetgo
./picsetgo -o output.png input.heic
```

On macOS, `brew install libheif pkg-config` provides the library and build
metadata. Other platforms need equivalent headers, libraries and codec support.
Dependent applications import `formats/all` or `formats/heic` and build with
`-tags libheif`. Native distributions need the shared library and codec plugin.
Without this backend (including `CGO_ENABLED=0`), HEIC remains recognized but
returns an error explaining the required setup.

The native HEIC decoder reads the primary still image, preserves transparency
and applies crop, rotation and mirroring. Output is 8-bit RGB with straight
alpha; higher bit depths are reduced with a warning. Animation, HDR rendering,
and application-level ICC color management are unavailable in the pixel decoder.
Use the [metadata adapter](#metadata) to extract EXIF and XMP separately.
Generic HEIF files need a HEVC brand to be recognized as HEIC. The decoder caps
image area at 100 million pixels and retains libheif's other limits; native
memory limits are also tightened on libheif 1.20 and newer.

## Primary-image metadata and caller decode limits

AVIF and HEIC expose `DecodeConfig(io.Reader) (image.Config, error)` and
`Decoder.DecodeConfig([]byte, *DecodeOptions)`. Config reads container metadata
without decoding pixels; its reader adapter buffers encoded input within the
existing 512 MiB limit and leaves the reader owned by the caller. AVIF reports
coded primary dimensions before crop/rotation/mirror, following gav1d; HEIC
reports the transformed native handle dimensions. Do not assume both config
results have the same transform policy as the decoded output.

`Decoder.DecodeWithOptions([]byte, *DecodeOptions)` preserves the normal result
and alpha/orientation behavior while tightening limits. Nil options or zero
fields retain defaults; negative fields reject, and larger values cannot loosen
the library defaults. Existing Decode and reader entry points remain compatible.

```go
config, err := avif.DecodeConfig(reader)
// Handle err before using config.Width and config.Height.
img, err := (avif.Decoder{}).DecodeWithOptions(data, &avif.DecodeOptions{
    MaxWidth: 2048, MaxHeight: 2048, MaxPixels: 2048 * 2048,
    MaxDecodedBytes: 32 << 20,
})
```

AVIF uses the standard pure-Go gav1d backend. MaxWidth/MaxHeight constrain both
signalled coded primary dimensions and returned transformed output. MaxPixels
also constrains actual AV1 frame and grid allocations. MaxDecodedBytes uses a
conservative eight bytes per pixel even for 8-bit headers and also tightens the
codec pixel cap. This is a **per-frame/raster allowance**, not total parser,
reference-frame, alpha, conversion or process memory. Metadata-only Config does
not require capacity for the future decoded raster. No total-memory guarantee
is offered for AVIF.

With libheif 1.20 or newer, `picsetgo.DecodeWithLimits` checks the HEIC
dimensions and decodes the full image using the same native context.
Older versions retain the separate header check.

HEIC DecodeOptions has MaxWidth, MaxHeight, MaxPixels and MaxMemoryBytes.
MaxPixels additionally checks the underlying coded image behind a crop.
MaxMemoryBytes limits libheif-managed blocks/total memory and requires libheif
>= 1.20 when explicitly set. Codec-private workspace and the C-owned encoded
snapshot are outside that cap. Default Decode retains the >= 1.16 build floor.

## Metadata

The HEIF adapter reads XMP and EXIF items linked to the primary picture and
prefers XMP when both standards supply a field. It exposes the original item
bytes and associated ICC profiles in `Native`. Reported dimensions come from
the primary item's spatial extent before rotation or cropping. The `heif`
registry key accepts generic HEIF and HEIC brands.

Edits synchronize existing copies of the changed field and preserve encoded
image items, including alpha and auxiliary images. Image sequences, indexed
media, unsupported item locations and edits to metadata shared with a
secondary image return an error. Rewrites append an updated item index and
metadata payloads to preserve the original media offsets. Each edit can
increase file size and move the active index farther from the start of the file.
Removing a field removes it from the active metadata. Earlier bytes can still
be recovered from the output, so this operation is unsuitable for privacy
redaction. EXIF, XMP and ICC data have a combined 16 MiB limit.
[AVIF specification](https://aomediacodec.github.io/av1-avif/latest-approved.html) ·
[HEIF specification](https://www.iso.org/standard/87576.html)

See the [metadata adapter reference](../metadata/adapters.md) for field support and editing restrictions.
