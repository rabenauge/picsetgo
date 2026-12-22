# Quite OK Image

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: qoi -->

| Operation | Support |
| --- | --- |
| Input | RGB and RGBA images |
| Output | QOI (`.qoi`), with lossless 8-bit RGB or RGBA |

## Writing

The [QOI encoder](../../formats/qoi/encoder.go) writes a single image. It preserves
8-bit straight RGB and alpha samples, including RGB values under zero alpha
when the source stores them. Higher precision samples are reduced to eight
bits per channel. QOI uses the sRGB header flag by default and retains the
linear flag when re-encoding a decoded QOI image.

```sh
picsetgo -o image.qoi image.png
picsetgo -format qoi -o converted.qoi image.png
picsetgo -o restored.png image.qoi
```

In Go, import `formats/qoi` or `formats/all` to register the `qoi` encoder.
Use `qoi.Encode(w, img)` for an `image.Image` or
`picsetgo.Encode(w, src, "qoi", nil)` for a `*picsetgo.Image`.
In the [browser converter](../wasm.md#export-settings), select **QOI**
under **Save as**. No quality setting is needed.
