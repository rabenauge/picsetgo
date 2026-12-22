# NetPBM and PFM

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: netpbm -->

| Operation | Support |
| --- | --- |
| Input | NetPBM decoder for PBM, PGM, PPM, PAM and PFM, including binary 16-bit PGM/PPM and grayscale PAM with alpha |

## CLI example

```sh
picsetgo -info sample.ppm
picsetgo -o sample.png sample.ppm
```

For direct access to high-precision samples and native output, see [NetPBM and PFM sample APIs](../exports.md#netpbm-and-pfm-sample-apis).
