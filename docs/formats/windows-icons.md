# Windows icons and cursors

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: ico cur ani -->

## Input

- Windows icon decoder for PNG and DIB images, including bitfields and RLE (`.ico`)
- Windows CUR and ANI static and animated cursors, including hotspots and animation timing

## Output

Windows icons (`.ico`) with seven sizes and transparency

## Image collections

ICO and CUR expose individual renditions. CUR entries include hotspots. ANI entries follow playback order, including repeated frames. See [entry selection](../collections.md).

## ICO images and limitations

Run `picsetgo -o app.ico source.png` to create a Windows icon. In Go, import
`formats/ico` and call `ico.Encode(w, img)`, or select `"ico"` in the shared
export API. Each file contains 16, 24, 32, 48, 64, 128 and 256 pixel square
renditions. The encoder centers the source image, preserves its aspect ratio
and fills any margins with transparency. It stores each size as a 32-bit RGBA
PNG for Windows Vista and later.

### Supported ICO variants

- `.ico` files containing PNG images or DIB images with any of the
  [supported BMP header sizes](bmp.md#dib-headers-and-limitations), including 12-byte CORE headers.
- Uncompressed 1/4/8-bit indexed, 16-bit RGB555, 24-bit, and 32-bit DIBs;
  CORE headers support 1/4/8/24 bits.
- 16/32-bit `BI_BITFIELDS` and `BI_ALPHABITFIELDS`, including RGB565,
  generic masks and explicit alpha, using the shared DIB implementation.
- Bottom-up RLE4/RLE8 DIBs with a nonzero `biSizeImage` specifying the
  compressed XOR data length. The AND mask follows that entire data region.
- AND-mask transparency. For 32-bit `BI_RGB`, alpha bytes are used if any
  are nonzero; otherwise pixels start opaque and the AND mask determines
  transparency. Explicit bitfield alpha is preserved even when all values
  are zero. An AND-mask bit can make a pixel fully transparent in either case.
- 32-bit DIBs may omit the entire AND mask. Partial masks are rejected;
  other bit depths require a complete mask.
- Positive doubled DIB heights for XOR plus AND data. Directory dimensions
  must match the actual image; zero directory dimension bytes mean 256 pixels.
- For ICO files with multiple entries, `picsetgo.Decode` returns the largest
  decodable image. It prefers higher declared color depth on size ties and
  preserves directory order for equal candidates.
  Invalid entry offsets/sizes and undecodable payloads are skipped so a later
  valid image can be selected. `imageCount` retains the directory entry count.
- The [Image Collection API](../collections.md) lists all ICO renditions in
  directory order. Use `c.Entries()` to compare sizes and `c.Decode(i)` to
  load a specific rendition. An invalid entry returns an error without
  falling back to another size.

### Limitations

- Top-down ICO DIBs; the BMP negative-height interpretation is not applied
  to ICO's doubled-height layout.
- RLE ICO DIBs without a declared compressed image size; the [BMP limitations](bmp.md#dib-headers-and-limitations) also apply. PNG ICO entries are supported independently of
  unsupported PNG compression inside a DIB.
- Destination-dependent legacy XOR screen-inversion effects.

The tests in `formats/bmp`, `formats/ico`, and `internal/dib` cover concrete
pixel values, orientation, transparency, selection/fallback, truncation,
invalid input and arithmetic limits. BMP and ICO also provide fuzz targets.

## CUR and ANI

PicSetGo imports static Windows cursors (`.cur`) and RIFF ACON animations
(`.ani`). CUR shares the ICO decoder for embedded PNG and DIB images, including
alpha and AND-mask transparency. The standard decoder selects the largest readable rendition and
reports its top-left-relative hotspot as `hotspotX` and `hotspotY`. The masks
in some monochrome cursors tell Windows to invert whatever is behind the
pointer. A standalone image cannot reproduce those screen-dependent pixels.

ANI reads embedded CUR and ICO frames in playback order, including repeated
frames. The optional rate table and the animation's default rate use 1/60-second
ticks. GIF export converts their timing to centiseconds. PNG export uses the
first playback step. Smaller frames are padded with transparency at the right
and bottom so their original hotspot coordinates stay valid. Use `-info-json`
for the step sequence, timing in ticks and the individual source cursor hotspots. ANI files containing raw frame
data without embedded cursor or icon directories are unsupported.

```sh
picsetgo -info-json pointer.cur
picsetgo -o pointer.png pointer.cur
picsetgo -o animated.gif pointer.ani
```

Import `formats/cur`, `formats/ani` or `formats/all` to enable PicSetGo
detection. Use `cur.Decode(r)` or `cur.DecodeConfig(r)` for a known CUR
stream. CUR shares its four-byte prefix with common TGA files, so PicSetGo
also inspects the cursor directory during detection. The optional
`formats/stdimage` bridge registers ANI's RIFF signature.

See the [metadata adapter reference](../metadata/adapters.md) for field support and editing restrictions.

## ICO and CUR metadata

The read-only `metadata/ico` adapter handles both formats. Use `ico.Adapter{}`
for ICO and `ico.Adapter{Cursor: true}` for CUR. The adapter reports the
largest supported image header by default. Use `Registry.ForEntry` with the
zero-based directory index to inspect a specific rendition without fallback.

`PageCount` includes the entire directory. `Previews` lists icon payloads in
directory order with their original offsets, sizes and declared dimensions.
Entries with invalid ranges or cursor hotspots are skipped. The selected
entry supplies `PageIndex`, dimensions, technical details and, for CUR, a
top-left-relative `Retro.Hotspot`. DIB entries also report available pixel
density. Inspection leaves pixel data and transparency masks unverified.
