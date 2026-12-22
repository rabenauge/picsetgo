# Softimage PIC

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: softimagepic -->

| Operation | Support |
| --- | --- |
| Input | Softimage PIC images (`.pic`), including 16-bit channels and transparency |

## Reading

PicSetGo detects Softimage PIC by its binary signature, so a Radiance HDR file
with the same `.pic` extension still uses the Radiance decoder. The Softimage
decoder supports unsigned 8- and 16-bit channel samples, including split RGB
and alpha packets with different sample depths. It reads raw, pure RLE and
mixed RLE scanlines and preserves 16-bit precision when exporting PNG.

```sh
picsetgo -o picture.png render.pic
```

Import `formats/softimagepic` or `formats/all` for this decoder. To build a
CLI containing just these three importers, use
`make build FORMATS=softimagepic,cur,ani`.
