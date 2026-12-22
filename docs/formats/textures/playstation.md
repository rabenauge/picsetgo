# PlayStation TIM and TIM2

[Documentation](../../README.md) · [Format support](../README.md)

<!-- formats: tim tim2 -->

## Input

- PlayStation TIM decoder for 4/8-bit indexed and 16/24-bit direct-color images (`.tim`)
- PlayStation 2 TIM2 decoder for 4/8-bit indexed and 16/24/32-bit direct-color images (`.tm2`, `.tim2`)

## Output

PlayStation TIM with 4/8-bit indexed and 16/24-bit direct color (`.tim`)

## PlayStation TIM import and export

```sh
picsetgo -o texture.tim source.png
picsetgo -tim-bpp 4 -o sprite.tim sprite.png
```

Export defaults to 16-bit RGB555. Use `-tim-bpp 4` or `8` for an embedded
16- or 256-color palette, or `-tim-bpp 24` for full RGB. The 4-bit mode requires
a width divisible by four, and 8-bit requires an even width. Indexed output
keeps all distinct RGB555 colors that fit and quantizes larger palettes.
In indexed and 16-bit output, alpha below 128 becomes transparent. The other
pixels are visible, including black. The 24-bit mode composites alpha over white.

In Go, import `formats/tim` or `formats/all` to register the encoder. Use
`tim.Encode(w, img, &tim.EncodeOptions{BitDepth: 8})` or pass the same options
in `picsetgo.EncodeOptions.FormatOptions`. Export creates a new TIM from the
rendered pixels at VRAM (0, 0). The image and palette must fit in 1024 words
by 512 rows. Indexed output places its palette below the image, or to its
right when the image uses all 512 rows.

The TIM decoder supports uncompressed 4-bit and 8-bit images with an embedded
CLUT, 16-bit RGB555/STP images, and 24-bit RGB images. Widths are interpreted in
16-bit VRAM words; 24-bit row padding is skipped. VRAM positions, color depth,
original flags and palette information are exposed as metadata. TIM signatures
take precedence over raw screen-dump length heuristics.

If a CLUT contains several palettes, the first is used and a warning is returned.
Indexed images without an embedded CLUT, mixed-mode textures, compressed TIM
variants, and separate PXL/CLT files are not supported.

For indexed and 16-bit images, color word `0x0000` is transparent and `0x8000`
is opaque black. Other colors with the STP bit set are rendered opaque and
reported in `semiTransparentPixels` metadata with a warning: actual PSX blending
depends on GPU state and background data absent from TIM files. 24-bit images
are opaque, including black pixels.

Nonzero reserved flag bits are ignored with a compatibility warning, as required
by the bundled TIM samples. Blocks may have two-byte alignment padding; invalid
block sizes, dimensions and truncated data are rejected. Bytes after the first
image are ignored with a warning.

## Current PlayStation 2 TIM2 limitations

The TIM2 decoder supports standard revision 4 files with 16- or 128-byte
alignment, 4/8-bit indexed images, and 16/24/32-bit direct color. Palettes may
contain 16-bit RGBA, packed 24-bit RGB or 32-bit RGBA entries. Sequential
CSM1/CSM2 palettes and CSM1 compounded palettes are decoded in the correct order.

The first picture, base mipmap level and first palette are returned. Additional
pictures, mipmap levels and palettes are reported through metadata and warnings;
they are not treated as animation. Picture framing and mipmap size tables are
validated, and user/extended headers are skipped using the declared header size.
GS register values are preserved as metadata.

RGB16 uses A1B5G5R5, with the reference reader's zero-filled expansion of RGB
channels (maximum 248) and binary alpha. RGBA32 alpha is doubled and clamped to
255, so PS2 alpha `0x80` becomes fully opaque. RGB24 images/palettes are opaque.
GPU texture blending and TEXA/FBA/PABE rendering effects are not applied.

Other revisions, CLUT2 files, and game-specific tiled/swizzled image payloads
are not supported. The automated tests use synthetic fixtures without network
access. All eleven images from the original TIM2 reference archive were also
converted during development, including its CSM2 and 128-byte alignment variants.

See the [metadata adapter reference](../../metadata/adapters.md) for field support and editing restrictions.

See [texture metadata](../../metadata/textures.md) for layout information and native declarations.
