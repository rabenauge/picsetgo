# Native NetPBM/PFM samples

The legacy `*.ascii.pbm`, `*.ascii.pgm`, `*.ascii.ppm` and `netpbm.ppm`
images were moved here from the `testimgs` root. Their existing source notes
are in [SOURCES.md](../SOURCES.md).

The 14 sample fixtures were hand-authored during handoff integration, separately
from the encoder. They cover P1/P2/P3 and P4/P5/P6, all six supported PAM tuple
types, little-endian grayscale PFM and big-endian RGB PFM. They are additional
literal regressions, not captured outputs from the handoff's TypeScript code.

`formats/netpbm/sampled_fixtures_test.go` specifies exact integer/float samples
and selected preview pixels, then checks encoding size and native precision
through a complete roundtrip. The 16-bit gray samples include 4660 (0x1234),
so reducing them to eight-bit precision would fail. PFM samples also exercise
row order and byte order. No external image tools are required for the tests.

`tga-collision.ppm` is an additional hand-authored 3×1 P6 regression fixture.
Its RGB pixels are (1,2,3), (4,5,24), and (7,8,9). The newline at byte 2 and
pixel bytes at offsets 12–16 also satisfy TGA's header heuristic. Registry
tests require NetPBM to win this collision and retain its error attribution
when the pixel data is truncated. This is a minimal reproduction, not the
original user's image.
