# ZX Spectrum

[Documentation](../../README.md) · [Format support](../README.md)

<!-- formats: zxspectrum-scr -->

| Operation | Support |
| --- | --- |
| Input | ZX Spectrum `.scr` screen dump decoder |

## CLI example

```sh
picsetgo -o screen.gif screen.scr
```

## Reading and limitations

The ZX Spectrum decoder supports standard 6912-byte `.scr` screen dumps with
bitmap and attribute data. FLASH attributes are exposed as two animation frames
for GIF export. Headered snapshots or compressed viewer files are not decoded
yet.

See [native SCR context APIs](../../exports.md#zx-spectrum-scr-context-apis) for display attributes and conversion.
