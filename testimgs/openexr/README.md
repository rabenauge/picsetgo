# OpenEXR reference fixtures

The `.exr` files are unmodified copies from
[go-openexr v1.4.38, exr/testdata/conformance](https://github.com/mrjoshuak/go-openexr/tree/v1.4.38/exr/testdata/conformance).
[SHA256SUMS](SHA256SUMS) records their SHA-256 checksums.

Upstream's [generation script](https://github.com/mrjoshuak/go-openexr/blob/v1.4.38/scripts/gen-conformance-testdata.sh)
uses OpenImageIO's `oiiotool` and the reference C++ OpenEXR implementation to
write these files and read their expected pixels. They were not produced by
the Go decoder under test. To regenerate the originals, check out that upstream
tag, install OpenImageIO and run `scripts/gen-conformance-testdata.sh` there;
copy only the fixtures listed in SHA256SUMS into this directory.

- `grad_half_*`: 71×40 lossless gradients; the DWA variants are 35×40 and
  have separate lossy expectations.
- `grad_float_piz`: compressed FLOAT gradient, testing PIZ's 16-bit subplanes.
- `noise_float_*`: incompressible FLOAT data, exercising raw chunk fallback.
- `mixed_b44*`: mixed channel types and B44/B44A lossy HALF reconstruction.

`reference_pixels.json` contains the first, one-third, middle and last pixels
from upstream's corresponding `.golden` text files (positions are explicit).
Lossless HALF gradients share `grad_half.golden`; FLOAT gradients use
`grad_float.golden`; noise uses `noise_float.golden`. DWA uses each file's own
golden. Both mixed B44 fixtures use `mixed_b44.golden`, whose equivalence the
upstream generation script verifies. Pixel decimal values are copied unchanged.
Expected pixels are not regenerated with picsetgo.

Additional tiny scanline, PXR24 and tiled fixtures are assembled directly in
Go tests from literal IEEE sample bits and the
[documented file layout](https://openexr.com/en/latest/OpenEXRFileLayout.html),
without the upstream writer. They cover HDR, alpha, offset windows, edge tiles,
mipmap/ripmap levels and corrupt input.

Upstream source and fixtures are Apache-2.0, copyright 2025–2026 Joshua Kolden
and the go-openexr contributors. The original
[LICENSE](../../docs/licenses/go-openexr-LICENSE) and
[NOTICE](../../docs/licenses/go-openexr-NOTICE) are included.
