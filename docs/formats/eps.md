# Encapsulated PostScript

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: eps -->

| Operation | Support |
| --- | --- |
| Input | Encapsulated PostScript embedded TIFF and EPSI previews (`.eps`, `.epsf`, `.epsi`) |

## Reading a preview

PicSetGo opens the **embedded raster preview** at its stored pixel dimensions.
The CLI, Go API and WebAssembly converter all use the same pure Go decoder.
The preview may be small or monochrome even when the artwork is in color.
PicSetGo never executes PostScript or renders the vector artwork.

- Binary DOS EPS files can contain a TIFF preview. PicSetGo reads its first page.
- Text EPS files can contain an EPSI preview between `%%BeginPreview:` and
  `%%EndPreview`. PicSetGo supports 1, 2, 4 and 8 bits per pixel and returns
  8-bit grayscale. It also checks for EPSI in a DOS EPS without a TIFF section.

```sh
picsetgo -info-json drawing.eps
picsetgo -o preview.png drawing.eps
make wasm FORMATS=eps
```

In Go, import `formats/eps` or `formats/all` and call `picsetgo.DecodeFile`,
or use `eps.Decode(r)` directly. `eps.DecodeConfig(r)` reports the preview's
dimensions and color model. The decoded image has format `eps`, with
`Meta["embeddedPreview"]` set to `true` and `Meta["previewEncoding"]` set to
`tiff` or `epsi`. For EPSI, `Meta["bitsPerPixel"]` gives the stored depth.

Use `errors.Is(err, eps.ErrNoPreview)` to detect a missing preview or a file
with only a WMF or PICT preview. In that case, save the EPS with a TIFF or
EPSI preview in the source application. Damaged preview data returns a decode error.
