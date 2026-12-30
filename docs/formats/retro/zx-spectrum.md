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

## Edit display attributes

Use `metadata/retro.RewriteScreen` with format `zxspectrum-scr` to edit the
stored attribute plane. Each 8×8 cell has a single byte. Bits 0–2 are INK,
bits 3–5 are PAPER, bit 6 is BRIGHT and bit 7 is FLASH. The patch replaces
the entire byte for each selected cell. The 6144-byte bitmap and all other
cells stay unchanged. Standard SCR dumps have no stored RGB palette, border
color or load address.

The attribute index is `row * 32 + column`, from 0 at the top left to 767 at
the bottom right. Each index can appear once. For example, the following
JSON selects bright red ink, blue paper and FLASH in the top-left cell.

```json
{"attributes":[{"index":0,"value":202}]}
```

The same edit in Go uses the `metadata/retro` package, a reader `src` and a
separate writer `dst`.

```go
patch := retro.ScreenPatch{
    Attributes: []retro.ScreenCell{{Index: 0, Value: 0xca}},
}
return retro.RewriteScreen(ctx, "zxspectrum-scr", src, dst, patch)
```

## Reading and limitations

The ZX Spectrum decoder supports standard 6912-byte `.scr` screen dumps with
bitmap and attribute data. FLASH attributes are exposed as two animation frames
for GIF export. Headered snapshots or compressed viewer files are not decoded
yet.

See [native SCR context APIs](../../exports.md#zx-spectrum-scr-context-apis) for display attributes and conversion.
