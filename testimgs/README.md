# Test images and reference data

Files are grouped by format or by the reference corpus that supplies them.
Tests use committed native files, component buffers and lossless PNG references;
no image downloads or external decoders are needed for the normal Go suite.

## Format samples

| Directory | Contents |
| --- | --- |
| [amigaicon](amigaicon/) | Original standalone Amiga icon sample |
| [atari8scr](atari8scr/) | Legacy Atari Graphics 0 screen dump (`ATASCII.SCR`) |
| [cursors](cursors/README.md) | Windows CUR and animated ANI samples with hotspots and frame timing |
| [degas](degas/) | Original Atari ST PI1 samples |
| [gif](gif/) | Legacy `BYTELOCK.GIF` plus independent animation/disposal fixtures; see [generation notes](gif/README.md) |
| [iff](iff/) | ILBM and ANIM samples, including HAM, EHB, masks, compression and [synthetic ANIM-5 fixtures](iff/ANIM-fixtures.md) |
| [jpeg2000](jpeg2000/) | Synthetic RGBA JP2 and 16-bit grayscale J2K reference images encoded with Pillow/OpenJPEG |
| [koala](koala/) | Original C64 Koala sample |
| [neochrome](neochrome/) | Original Atari ST NEOchrome sample |
| [netpbm](netpbm/) | Legacy PBM/PGM/PPM images, [native sample fixtures and the PPM/TGA regression](netpbm/README.md) |
| [psd](psd/README.md) | Matching 16-bit RGB swatches in Photoshop PSD and PSB files |
| [tim](tim/) | Eight original PlayStation TIM samples |

Filenames, case and image bytes are retained when samples are moved. The
[source notes](SOURCES.md) record candidate origins and license information for
the formerly ignored legacy images. Format grouping does not change provenance.

## Reference corpora

These collections stay together with their manifests, components and expected
outputs. Their READMEs explain provenance, generated cases and corrections to
original expectations.

| Directory | Contents |
| --- | --- |
| [amiga](amiga/README.md) | Indexed ILBM exchange, raw planar and conversion references |
| [atari8](atari8/README.md) | Atari 8-bit codec, palette, analysis and conversion references |
| [atarist](atarist/README.md) | Atari ST/STE export, decoding, detection and conversion references |
| [c64bitmap](c64bitmap/README.md) | C64 bitmap conversion and native export references |
| [c64raw](c64raw/README.md) | C64 bitmap/character memory and companion components |
| [cameraraw](cameraraw/README.md) | Nikon D2H NEF fixture and reference data for an optional corpus of 20 RAW files |
| [doodle](doodle/README.md) | Original C64 Doodle fixtures and reference metadata |
| [openexr](openexr/README.md) | OpenEXR reference files, HDR pixel expectations and source checksums |
| [regression](regression/README.md) | Third-party Amiga icon and DDS inputs, independent PNG references, source manifest and licenses |
| [zxspectrum](zxspectrum/README.md) | SCR codec, analysis and conversion references |

JSON manifests use file references such as `$binary` and `$rgbaPNG`.
`internal/testfixture` expands these for the tests. A native file and a component
buffer may have identical bytes while serving different test cases; consult all
manifest and code references before combining or removing them.

Run `go test ./...` from the repository root. The broader test matrix is in
[docs/testing.md](../docs/testing.md). When relocating a fixture, update its Go,
manifest, documentation and regeneration-script paths together, preserving
source records and licenses.
