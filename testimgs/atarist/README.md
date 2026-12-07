# Atari ST/STE reference data

Extracted from `formats/atarist/testdata/ts-atari-st-export.json.gz` in the
2026-11-09 developer handoff. The 31 `atari-st.degas` export cases are in
`export-cases.json`, which retains their source palette, profile, options,
warnings and expected results. The 25 original output images are ordinary
`.pi1`, `.pi2` and `.pi3` files; their SHA-256 checksums are in the manifest.
Source indices are stored as nine deduplicated `.bin` files, one byte per
pixel in row-major order, referenced by `indicesFile`.

Six `literal` cases deliberately contain indices up to 255 regardless of the
selected mode. The handoff silently discarded their upper bits. These cases
are marked `rejectOutOfRange` and now test rejection without any output. Their
original output images are retained as historical reference, not as the new
expected export behavior. The remaining 19 accepted cases must still produce
the exact original bytes. Six originally invalid cases remain invalid.

`compressed-export-cases.json` adds the 26 `atari-st.degas-compressed` cases
from the same source, with 21 original `.pc1`/`.pc2`/`.pc3` output images.
They reuse the same nine index buffers. Fifteen valid compressed exports must
remain byte-identical; five originally invalid inputs remain invalid, and six
`literal` cases now reject out-of-range indices, just like uncompressed export.
The compressed cases also cover the Elite footer and retaining or omitting
unknown trailing data. All binary image files are unpacked and can be opened
directly; no gzip fixture or embedded image data is needed by the tests.

`remaining-export-cases.json` completes the original 89 export cases with
12 NEOchrome and 20 RAW cases. Their original outputs are real `.neo` and
`.raw` files. Seven NEOchrome and thirteen RAW cases remain byte-identical.
The `literal` cases reject invalid indices as above, and `neo-animation-40`
is marked `rejectInvalidAnimation`: its input no longer silently loses bytes
outside NEOchrome's eight-byte animation field. Originally rejected cases
remain rejected.

Additional manifests retain the handoff's remaining reference suites:

| Manifest | Cases | Source in the handoff |
| --- | --- | --- |
| `decode-cases.json` | 120 | `ts-atari-st.json.gz` |
| `auto-cases.json` | 37 | `ts-atari-st-auto.json.gz` |
| `conversion-cases.json` | 230 | `ts-atari-st-conversion.json.gz` |

`inputs` holds native decoder inputs, `components` holds binary reference
components, and `conversion` contains lossless RGBA PNG source images,
including hidden RGB at alpha zero. The `$binary` and `$rgbaPNG` references
are loaded by `formats/atarist/reference_test.go`. Content hashes in filenames
deduplicate repeated inputs; no production encoder generates expected files.

Corrections to the fork's expectations are explicit: sixteen decoder and four
automatic-detection cases now respect DEGAS monochrome polarity. Four decoder
cases report STE hardware when STE palette bits determine the decoded colors.
Their previous palette, pixel hashes or profile are retained in
`originalExpected`; the `correction` field explains each difference. All other
decoder, detection and conversion expectations are unchanged.

The DEGAS export tests also decode accepted outputs with the existing decoder and
compare index hashes. They do not compare RGB hashes from the fork's separate
decoder: the current decoder uses different ST component scaling and does not
interpret STE palette extensions. The new `atarist.DecodeContext` tests cover
ST/STE colors directly; existing `degas`/`neochrome` implementations are unchanged.
