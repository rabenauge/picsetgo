# ZX Spectrum context API references

`ts-spectrum.json` contains the developer handoff's original SCR codec,
analysis and conversion expectations. Embedded buffers are real native files
and source/expected RGBA arrays are lossless PNGs, including hidden RGB.
The test loader reconstructs `$binary` and `$rgbaPNG` references; expected
values are unchanged. The corpus contains 26 PNGs and 60 native/component files.

The explicit context API uses normal RGB component 205 and bright 255, retains
FLASH attributes and produces a static first-phase preview. The registered
legacy decoder retains its existing palette and animation behavior. Full native
Bitmap/Attributes preservation deliberately takes precedence over preview pixels
when the caller supplies the matching FormatID; see docs/exports.md.
