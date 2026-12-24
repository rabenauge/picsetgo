# NetPBM, PFM and PHM

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: netpbm phm -->

| Operation | Support |
| --- | --- |
| Input | NetPBM decoder for PBM, PGM, PPM, PAM, PFM and PHM, including binary 16-bit PGM/PPM and grayscale PAM with alpha |
| Metadata | Read sample layout and header comments using the `netpbm` registry key. PFM and PHM also expose byte order and scale. |

## PHM import

The input format key is `phm`. The decoder is included in the `netpbm`
package and uses its metadata adapter.

Portable HalfFloatMap stores one grayscale channel (`Ph`) or three RGB channels
(`PH`) as 16-bit floating-point samples. A negative scale selects little-endian
storage and a positive scale selects big-endian storage. The preview applies
the absolute scale and Reinhard tone mapping to produce 8-bit sRGB.
Use `netpbm.DecodeSamplesContext` for the original values and to override the
default bottom-up row order.

PHM accepts `#` comments before the scale. The metadata reader recognizes
UTF-8 and falls back to Latin-1. It preserves comment order during transfer
to formats that support multiple comments. PHM headers are limited to 1 MiB.

## CLI example

```sh
picsetgo -info sample.ppm
picsetgo -format-capabilities phm
picsetgo -metadata scene.phm
picsetgo -metadata-policy preserve -o scene.png scene.phm
```

For direct access to high-precision samples and native output, see [NetPBM and PFM sample APIs](../exports.md#netpbm-and-pfm-sample-apis).
