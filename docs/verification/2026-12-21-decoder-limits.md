# Decoder memory limits, 2026-12-21

## Results after the fixes

The repeat run used the same 2,731 inputs, registry and measurement code as
the original review below. All 66 registered formats passed the measured
limits. The [updated matrix](2026-12-21-decoder-limits-fixed.tsv) and the
[original matrix](2026-12-21-decoder-limits.tsv) use the same columns.

| Check | Original | After fixes |
| --- | ---: | ---: |
| Successful full decodes with default limits | 2,722 | 2,731 |
| Successful still previews with default limits | 2,716 | 2,731 |
| Full decodes accepted at the four- or eight-byte estimate | 2,687 | 1,984 |
| Of those, primary buffers over budget | 72 | 0 |
| Additional full decodes over budget across distinct frames | 63 | 0 |
| Full-size previews accepted at the estimate | 2,680 | 2,570 |
| Of those, primary buffers over budget | 71 | 0 |

All inputs failed both one byte below the encoded length and at a one-byte
decoded budget. All 2,027 width, 2,011 height and 2,323 pixel tests just
below the original dimensions failed as expected. All 2,731 inputs failed
one byte below the generic raster estimate on both paths. At that estimate,
the remaining rejections reflect costs such as original mask indices,
float planes, layer rasters or block padding. Every limit rejection in the
matrix matched the corresponding sentinel. The instrumented and ordinary
builds agreed. Entry counters cover only ordinary `Decode` calls. They do
not track the new `DecodeLimited` or still-image methods.

- The 1 × 1 OpenRaster document with a 512 × 512 layer was rejected at
  both four and eight bytes. The layer loader reserves the reconstructed
  canvas, counts distinct layer sources once and checks group surfaces.
- The 51-frame ANIM file failed full decoding at 408,320 bytes. Its still
  preview succeeded. Cumulative Go allocations dropped from 21,737,160 to
  732,536 bytes. The 16-frame GIF also returned just its first frame as a
  preview and failed the undersized full-decode budget. Tests cover repeated
  ANI references and masked ILBM, PBM and ACBM cycles.
- Rejection of the 1024 × 1024 ICNS file at one byte used 2,464 bytes of
  cumulative Go allocations on the buffered full path, down from 4,281,584.
  The registry now inspects headers. The direct `icns.DecodeConfig` reader
  retains its existing pixel-validated fallback contract. Classic Amiga icon
  dimensions can still be unknown at identification. The selected variant
  checks its own dimensions before creating its raster.
- Six GIFs with extra image data now use the existing tolerant first-frame
  reader and report a warning. Three Art Studio and six ZX Spectrum inputs
  had plausible DEGAS headers but incomplete PackBits streams. The registry
  checks the packet lengths without expanding pixel data. All 47 original
  DEGAS inputs still decode.
- The 1 × 4096 gray JPEG needs 32,768 bytes. Both lossy WebP fixtures
  enforce their 384- and 416-byte allocations. Embedded RAW JPEGs use the
  same plane calculation. AVIF and HEIC preserve diagnostic details and
  expose `ErrDecodeLimit`, including libheif security-limit errors.

The complete libheif suite passed in 112 packages with tests. The selected
pure Go and race suites passed in 22 and 24 packages respectively. Chromium
passed the browser suite and all three rebuilt WebAssembly bundles matched.
The measurements describe this corpus and do not bound total process memory.

## Original review

**The caller's decoded-byte limit is not a hard bound on the pixel buffers
returned or allocated by every decoder.** All 66 registered formats rejected
undersized encoded inputs. Dimension tests also rejected oversized results.
Some limits take effect after pixel allocation. Other paths accept data
whose pixel buffers exceed the estimate.

[Per-format results](2026-12-21-decoder-limits.tsv) · [Test instructions](../testing.md#bounded-previews)

## Reproduced findings

| Priority | Path | Evidence |
| --- | --- | --- |
| High | OpenRaster layers and composite | A 1 × 1 canvas without a merged PNG, with a 512 × 512 layer, succeeded with `MaxPixels: 1` and `MaxDecodedBytes: 8`. Full and preview results retained the 1,048,576-byte layer through `Image.Hardware`. With a four-byte budget the composite failed after processing the layer. |
| High | Animations and color cycling | `testimgs/iff/Tie.iff` returned 51 frames with 20,824,320 bytes of unique pixel slices under a 408,320-byte limit. Preview discarded the frames after decoding. The preview call allocated about 21.7 MB in total. A generated 16-frame 64 × 64 GIF returned 65,536 index bytes under a 16,384-byte limit. Its preview correctly used only the first frame. |
| High | Native floating-point rasters | `testimgs/openexr/grad_float_piz.exr` accepted 22,720 bytes for 71 × 40 pixels while retaining 45,440 bytes across four float32 planes. `formats/jpegxr/testdata/rgbafloat-interleaved.jxr` accepted 1,976 bytes and retained 3,952. DDS and PowerVR float textures also retained 12 or 16 bytes per pixel. |
| High | ICNS and Amiga icons | All 14 ICNS samples entered pixel decoding during header inspection. With a one-byte limit a 1024 × 1024 PNG inside an ICNS `ic10` element allocated about 4.28 MB before rejection. The same standalone PNG used about 2.3 KB for full-decode rejection. 69 Amiga icons reported unknown dimensions and entered the decoder before rejection. |
| Medium | Row and block padding | A synthetic 1 × 4096 grayscale JPEG succeeded under a 16,384-byte limit with a 32,768-byte `image.Gray.Pix` slice. An 8 × 4 WebP retained 416 bytes under a 128-byte limit. A 5 × 3 JPEG embedded in camera RAW retained 384 bytes under 60 in full decoding. Its preview rejected the tight budget. |
| Medium | Limit error reporting | Eight AVIF samples and one HEIC sample rejected the four-byte-per-pixel estimate without matching `ErrDecodeLimit`. AVIF explicitly requires eight bytes per pixel. The native HEIC error reported an allocation limit. One rotated AVIF also returned a format-specific height error. No oversized result was returned in these cases. |

### Why these cases differ

- [The shared preflight](../../preview.go) estimates four or eight bytes
  from the Go color model. A display model cannot express floating-point
  channels, padded rows, secondary rasters or a set of animation frames.
  Each estimate was checked against the actual lengths of the sample slices.
  Among 2,687 successful full decodes at the estimate, **72** retained more
  primary pixel bytes than allowed across seven formats. Another **63**
  exceeded the estimate when distinct animation buffers were included.
  Among 2,680 successful full-size previews at the estimate, **71** exceeded
  it in the primary raster. These counts exclude metadata and codec workspace.
- [OpenRaster](../../formats/openraster/decoder.go) starts the layer loader
  with the library-wide byte ceiling. Its header does not distinguish an
  eight-byte render surface from a four-byte image. A saved projection can
  take a different, bounded PNG preview path. The ten full decodes and seven
  previews that entered the ordinary decoder just below the estimated size
  are separate from the synthetic 512 × 512 layer case.
- [ICNS](../../formats/icns/decoder.go) decodes to choose a readable rendition.
  [Classic Amiga icons](../../formats/amigaicon/pngicon.go) have no reliable
  gadget-only size. PNG icons can have a separate selected image. A successful
  final check cannot recover memory already spent on candidate rasters.
- [ANI](../../formats/ani/decoder.go), [GIF](../../formats/gif/limits.go) and
  [IFF](../../formats/iff/anim.go) have independent safeguards. The generic
  limit does not sum their frame storage. IFF color cycling also produces
  frames for the registered ILBM, PBM and ACBM formats.

## Verification scope

Linux amd64, Go 1.27.4, libheif 1.23.7. The code under test was
`d55c05e`. The subsequent `4516913` changed documentation and a Go comment
only. No production decoder edits were made for this review.

1. A temporary Go overlay recorded inputs of up to 8 MiB from successful
   registered byte decoders during the package tests. Deduplication yielded
   2,727 samples. Four additional synthetic inputs covered BLP2, KTX1 and
   multi-pixel PSD and TPL. All 2,731 inputs had distinct SHA-256 digests.
   Classification used the complete registry's `Identify` result. Every
   format had at least one successful full and preview decode and a
   multi-pixel input.
2. With the default budgets, 2,722 full decodes and 2,716 previews succeeded.
   Nine samples accepted by individual Art Studio and ZX Spectrum decoders
   matched DEGAS in the complete registry and failed during decompression.
   Six GIFs with extra image data succeeded via the tolerant full decoder
   and failed in the standard first-frame preview path. These baseline
   differences are excluded from the respective success counts.
3. For each input, test `DecodeWithLimits` and `DecodePreviewBytes` with
   `MaxInputBytes` one byte below the encoded length, `MaxDecodedBytes: 1`
   and `MaxPixels: 1` separately. Every short input failed before a registered
   pixel decoder ran. All 2,731 one-byte decoded budgets failed on both paths,
   including 83 calls per path that already entered a decoder. Both paths
   rejected 2,325 one-pixel budgets. All accepted results fit in one pixel.
4. For successful full decodes, set the original width, height and pixel
   count limits separately to one below the decoded dimensions or area,
   skipping zero values because zero selects defaults. All 2,018 width,
   2,002 height and 2,314 pixel cases were rejected. Preview dimensions are
   fit targets, so only the pixel test was repeated for previews. All 2,314
   were rejected. ICO and CUR fallback can return a smaller rendition than
   the header candidate. A tight budget can reject the candidate first.
5. The byte estimate uses the original decoded raster size and the
   four-or-eight-byte rule in `rasterBytes`. All 2,722 tests one byte below
   the estimate were rejected on both paths. At the estimate, measure the
   primary raster and distinct frame slices on the original code with
   `FullSize: true` for previews. Count slice length times element size,
   deduplicating repeated pointers. Exclude palettes, input bytes, metadata,
   spare capacity and private work buffers. Secondary layers were checked
   separately. The matrix counts observed cases, without extrapolating
   prevalence to users' files.
6. Decoder-entry counts used temporary counters on the 66 registered
   `Decode([]byte)` implementations. Special preview and limited methods
   may allocate independently of those counters. All matrix outcomes,
   bounds and frame counts matched a second run without the overlay.
   The allocation examples use differences in Go `runtime.MemStats.TotalAlloc`
   around single calls with GC suspended. These are cumulative Go allocations.
   Peak RSS, native allocations and concurrent requests are outside this metric.

The [matrix](2026-12-21-decoder-limits.tsv) gives input and success counts,
then rejections, entries into ordinary decoders, successful decodes at the
estimate and the observed overages. Zero in an overage column means none
was measured on this corpus. The checks do not prove an upper bound on
all possible inputs.

### Package checks

The full suite passed in 112 packages with tests. The selected pure-Go and
race suites also passed. The native JPEG and PNG tests cover coefficients,
scan counts, Adam7, cancellation and reduced output budgets.

```bash
go test -vet=off -count=1 -tags libheif ./...
CGO_ENABLED=0 go test -vet=off -count=1 . ./formats/all ./internal/imagelimit ./adapters/nativepreview/...
go test -vet=off -race -count=1 -tags libheif . ./internal/imagelimit ./formats/{icns,amigaicon,ico,ani,openraster,cameraraw,psd} ./adapters/nativepreview/...
go test -vet=off -count=1 -tags libheif ./formats/{amigaraw,amigaplanar,atari8,atarist,c64raw,c64bitmap,stdimage}
```

The separate Amiga, Atari and C64 APIs validate their own layouts and input
sizes. These packages and the standard image adapter passed their tests.
They do not expose the shared registry's caller budget. The matrix covers
the 66 registered formats, without claiming that every direct entry point,
encoder or third-party decoder uses those limits.

## Completed follow-up checks

- [x] Pass the caller budget to OpenRaster layers and render surfaces. Check
  selected and fallback icon rasters before allocating them. Exercise ICNS
  and classic and dual-state Amiga icons with tiny budgets.
- [x] Account for actual sample depth, channel count, plane padding and
  scanline stride before allocation. Include DDS, PVR, JPEG XR, OpenEXR,
  JPEG, WebP and embedded RAW JPEGs.
- [x] Budget distinct retained animation and color-cycle frames. Avoid
  materializing later frames for still previews where possible. Test GIF,
  ANI, ANIM, ILBM, PBM and ACBM.
- [x] Preserve the codec error while making caller limit failures detectable
  through `errors.Is(err, picsetgo.ErrDecodeLimit)` for AVIF and HEIC.
- [x] Review the six tolerant GIF preview differences and the nine ambiguous
  retro signatures separately before changing format-selection behavior.
