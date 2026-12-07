# C64 RAW reference data

`cases.json` contains all 168 cases from the developer handoff's
`formats/c64raw/testdata/ts-c64-raw.json.gz`. Original inputs, components,
native indices, expected pixels, palettes and errors are unchanged.

Memory dumps and companion buffers are real files in `binary`; expected
RGBA images are lossless PNGs in `images`, including hidden RGB where present.
`$binary` and `$rgbaPNG` references are expanded only by the test loader.
RAW files need the mode, palette and companion information in the manifest;
they are not automatically detectable containers.

Additional tests cover output ownership and independent returned metadata.
