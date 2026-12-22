# DCX

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: dcx -->

A DCX document contains individually encoded [PCX images](pcx.md).
`picsetgo.Decode` and `dcx.Decode` load the first page. Open a
[collection](../collections.md) to list or export individual pages.
Each page has its own dimensions, color mode and palette.

```sh
picsetgo -collection scan.dcx
picsetgo -entry 1 -metadata-json scan.dcx
picsetgo -entry 1 -metadata-policy preserve -o second.png scan.dcx
picsetgo -entry 1 -set-metadata dpi=300:150 -o edited.dcx scan.dcx
picsetgo -entry 1 -remove-metadata dpi -o cleared.dcx edited.dcx
```

## Page metadata

Page indices start at zero. Use `c.Metadata(i)` or register
`dcx.Adapter{Page: i}` from `metadata/dcx`. The result includes
`PageIndex`, `PageCount`, dimensions, sample depth, color model, compression
and the original 128-byte PCX header in `Native`.

PicSetGo treats nonzero horizontal and vertical resolution values as pixels
per inch. Some older screen captures store display dimensions in these
fields. Check the values before transferring them to a print format.

Set `dpi` to an integer or an `X:Y` pair from 1 to 65535. You can also edit
`xResolution` and `yResolution` separately. The unit is implicit. Removing a
value writes zero. Edits preserve all other bytes, including every page's
encoded pixels and palettes.

## Browser and WebAssembly

Open the document in the [browser converter](../browser.md) and choose
**Page 2** under **Image entry** to preview or export the second page.
The [JavaScript example](../wasm.md#edit-a-dcx-page) shows how to change
that page's resolution and keep the complete document.

## Limits

The reader accepts compact and padded directories with up to 1024 page
offsets in increasing order. Pages use the same RLE layouts as the PCX
decoder. There is no DCX image encoder or support for descriptive text tags.
