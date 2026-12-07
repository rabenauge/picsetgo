# Amiga native reference data

The four top-level JSON manifests preserve the developer handoff's
`ts-amiga-exchange`, `ts-amiga-raw`, `ts-amiga-conversion` and
`ts-amiga-ilbm-inputs` evidence. They cover seven indexed display profiles,
341 exchange cases, 357 raw cases, 438 conversions and auxiliary container,
palette and error cases.

Embedded binary buffers are real IFF, bitmap, palette and component files under
`assets`; RGBA arrays are lossless PNGs, including hidden RGB. `$binary` and
`$rgbaPNG` references are expanded by package-local test loaders. Identical
assets are deduplicated by content hash. The original source metadata and
reference expectations remain available.

The imported implementation omitted explicit PAL/NTSC monitor selection from
CAMG and encoded SuperHires without its HIRES bit. Corrected expected outputs
select PAL `0x00021000` or NTSC `0x00011000`, with SuperHires key `0x8020`.
Affected records retain `originalExpected` and a `correction` explanation;
both original and corrected native files remain in `assets`. Literal mode-bit
tests separately check PAL/NTSC, interlace, Hires, SuperHires and EHB.

Further regressions cover invalid source palette references, nil writers and
cancellation at the final source pixel. RAW inputs require their manifest's
geometry, ordered palette, layout and display profile; they cannot be guessed
from a filename alone.
