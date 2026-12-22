# Farbfeld

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: farbfeld -->

| Operation | Support |
| --- | --- |
| Input | Farbfeld decoder preserving full 16-bit RGBA channels, including PNG export |
| Output | Farbfeld (`.ff`), with lossless 16-bit RGBA |

## Writing

Farbfeld stores uncompressed red, green, blue and alpha samples as four
16-bit big-endian values per pixel. PicSetGo preserves straight-alpha color
values and expands each 8-bit sample to the full 16-bit range.

```sh
picsetgo -o image.ff image.png
picsetgo -o restored.png image.ff
```

Import `formats/farbfeld` or `formats/all` to register the `farbfeld`
encoder. Use `farbfeld.Encode` to write an `image.Image` directly.
