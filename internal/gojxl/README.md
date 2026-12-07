# JPEG XL decoder source

This directory contains the decoding portion of gojxl v0.2.0 at commit
`4bc08756de6e8274a6cb8ed33d53d86537d71067`. It uses the upstream
`internal/jxl`, `internal/entropy`, `internal/par` and bit reader packages.
The Picsetgo entry points and raster conversion live in
[`formats/jpegxl`](../../formats/jpegxl). [gojxl v0.2.0](https://github.com/bdrtr/gojxl/tree/v0.2.0)

The import paths point into Picsetgo. Upstream test files, encoder exports and
bit writers are omitted. Picsetgo adds per-decode canvas, frame and buffer
checks, a header-only entry point, and bounds for container parts, TOCs, ICC,
modular channels and patch/spline allocations. It releases the temporary
canvas after rendering each frame and omits the file-based ACS debug dump.
The core entropy decoders, inverse transforms and color reconstruction use
the upstream algorithms.

The upstream [license](LICENSE) and [third-party notices](THIRD_PARTY_NOTICES.md)
accompany this source. The notices cover the full upstream project.
