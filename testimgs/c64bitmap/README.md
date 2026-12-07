# C64 bitmap conversion references

`cases.json` preserves the handoff's 48 conversion and eight rejection cases
from `formats/c64bitmap/testdata/ts-c64-bitmap.json.gz`. Source/expected RGBA
pixels are lossless PNGs in `images`; indices and hardware components are in
`binary`, and reference native output files are in `encoded`. Content hashes
deduplicate identical files. No encoded images are embedded in the manifest.

The original evidence includes eight Koala cases where a second conversion
changed pixels. The handoff's Go implementation already preserves the prepared
cell packing to avoid that defect. Tests require export to preserve the actual
converted pixels and native indices; the original defective output files remain
as evidence, not as the expected new output. Existing Doodle, Art Studio and
Koala decoders additionally verify all 72 corresponding converted exports.

Boundary regressions cover invalid palettes before allocation, metadata
ownership, typed-nil writers and cancellation during writing.
