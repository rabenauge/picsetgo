# MacPaint

[Documentation](../../README.md) · [Format support](../README.md)

<!-- formats: macpaint -->

PicSetGo reads [MacPaint documents](https://ciderpress2.com/formatdoc/MacPaint-notes.html)
with a version 0 or 2 header, either as a standalone data fork or in a
MacBinary file of type `PNTG`. The decoder returns a 576 × 720 grayscale
image with black and white pixels. Detection validates all 720 PackBits
rows because a bare MacPaint header has no unique signature.

```sh
picsetgo -o drawing.png drawing.mac
picsetgo -metadata-json drawing.mac
```

The read-only `macpaint` metadata adapter reports the file version, dimensions,
compression and bitmap location. Native blocks retain the 38 fill patterns
for version 2 and the optional MacBinary header. The decoder also reports
the MacBinary filename and creator in `Image.Meta`. Resource forks are skipped.
