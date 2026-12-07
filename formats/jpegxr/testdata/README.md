# JPEG XR reference fixtures

The checked-in images use synthetic input samples. jxrlib revision
`0e9a58411bc876a2737963c54748cfc40744a326` generated most of the streams
and corresponding expected rasters. Tests load the already decoded
references using Go. The native tools are only used to regenerate data.

For the 51×41 grayscale and RGB vectors, use the following source samples
with `x=0..50` and `y=0..40`. Reduce 8-bit samples modulo 256.

| Channel | Sample |
| --- | --- |
| Gray | `7*x + 13*y + 3*x*y` |
| Red | `3*x + 19*y + x*y` |
| Green | `11*x + 5*y + 4*x*y` |
| Blue | `17*x - 9*y + 3*x*y` |
| Alpha | `5*x - 23*y + 3*x*y` |

Use P5/P6 inputs for grayscale and RGB, and a TIFF with four unsigned,
unassociated 8-bit samples per pixel for RGBA. Run
`JxrEncApp -i SOURCE -o OUTPUT -c FORMAT OPTIONS` and
`JxrDecApp -i OUTPUT -o REFERENCE.tif -c FORMAT`. Normalize TIFF sample
ordering to grayscale, RGB or RGBA before saving each reference PNG.

| Fixture | Format | Encoder options |
| --- | --- | --- |
| gray-spatial | 2 | `-q 1 -l 0 -f` |
| gray-lossy | 2 | `-q 0.77 -l 2` |
| rgb-spatial | 9 | `-q 1 -l 0 -f` |
| rgb-tiled-frequency | 9 | `-q 0.8 -l 1 -U 2 2` |
| rgb420 | 9 | `-q 0.45 -l 2 -d 1` |
| rgb422 | 9 | `-q 0.65 -l 1 -d 2 -f` |
| rgb-dc | 9 | `-q 0.8 -l 0 -s 3` |
| rgb-lp | 9 | `-q 0.8 -l 0 -s 2` |
| rgb-no-flex | 9 | `-q 0.8 -l 0 -s 1` |
| rgb-trim | 9 | `-q 0.8 -l 0 -F 2` |
| rgba-planar | 22 | `-q 1 -l 0 -a 2` |
| rgba-interleaved | 22 | `-q 1 -l 0 -a 3 -f` |
| gray16 | 3 | `-q 1 -l 0` |
| rgb16 | 10 | `-q 1 -l 1` |

The 16-bit grayscale source is `(1801*x + 2579*y + 403*x*y) mod 65536`.
The 16-bit RGB source channels are `413*x + 2153*y + 251*x*y`,
`910*x + 351*y + 607*x*y` and `1100*x - 407*y + 39*x*y`, modulo 65536.
For these vectors, the jxrlib PNM reader on the little-endian build expects
little-endian source samples. The decoded TIFF uses 16-bit channels. The
`rgb16.rgb16` reference contains big-endian interleaved RGB samples.

The `*-legacy` files change the codestream revision byte of the corresponding
stream to 0x10 and compare the legacy overlap operators with jxrlib. The
`rgb-hard*-2` cases were encoded with jxrlib's `bUseHardTileBoundaries`
enabled, 2×2 tiles and overlap 2. The 4:2:2 case is spatial. The other two
use frequency layout.

The bilevel cases use `-c 1 -q 1 -l 0 -f` with `-b 0` and `-b 1`.
Both inputs represent the same grayscale pattern with the appropriate bit
polarity. The `.gray` oracles normalize the decoded TIFF to one byte per
pixel. The CMYK fixture was encoded with `-c 17 -q 1 -l 0 -f` and a reference
test application whose TIFF loader preserves a four-channel CMYK input.
The stock decoder produced the interleaved `.cmyk` sample file.

The 19×13 float cases use TIFF inputs with floating-point sample tags.
They cover negative, subnormal and greater-than-one values. The
`*-reference.raw` files contain native little-endian interleaved half or
single IEEE sample bits from the decoded TIFF. Reference test application
patches selected the requested float TIFF GUIDs and the three-channel
96bpp FLOAT RGB format. The float32 encoder rounds the two deliberately
over-precise inputs according to its 13-bit mantissa setting.

The `t835-*` inputs use the separate T.835 (2016) `jpegxr` encoder.
`t835-rgba-planar` contains the same synthetic source as `rgba-planar`.
The two quantization fixtures use the RGB PPM and
`-Q per-macroblock.qp` with `-m -l 0` for frequency layout and
`-l 1` for spatial layout. Decode with `jpegxr -o REFERENCE.ppm INPUT`
and store the RGB samples as PNG. The premultiplied image uses the RGBA
formula above with each RGB component multiplied by alpha and divided by
255, rounded down. It was encoded with
`-c -r -W 51 -H 41 -M 32 -a 1 -l 0 -q 0`. The raw T.835 output is BGRA,
so its reference reorders those bytes to RGBA.

The lossy interleaved `rgba-lossy420` and `rgbahalf-lossy` streams use
jxrlib with `-q 0.45 -Q 15 -a 3 -l 0`, with formats 22 and 25 respectively.
The HALF image uses `-d 3`. Decode these streams with T.835 to raw samples
for the standard per-plane alpha rounding. Store the 8-bit BGRA samples
as an RGBA PNG and the HALF samples as little-endian raw data.

The benchmark streams use a synthetic RGB gradient with colored ellipses.
The 640×480 file uses `-c 9 -q 0.84 -l 1`. The 1920×1080 file uses
`-c 9 -q 0.6 -l 2 -d 1 -U 3 2`.

Sources for the reference tools and algorithms.
[jxrlib](https://github.com/mircomir/jxrlib),
[ITU-T T.832](https://www.itu.int/rec/T-REC-T.832-201906-I/en),
[ITU-T T.835](https://www.itu.int/rec/T-REC-T.835-201608-I/en).
