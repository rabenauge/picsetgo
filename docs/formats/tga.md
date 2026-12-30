# TGA

[Documentation](../README.md) · [Format support](README.md)

<!-- formats: tga -->

| Operation | Support |
| --- | --- |
| Input | TGA/TARGA decoder for color-mapped, truecolor, and grayscale images |
| Output | TGA 2.0 truecolor, raw or RLE |

For left-origin 24-bit and 32-bit images the reader converts BGR or BGRA
rows directly to straight RGBA. The row order follows the stored origin.
Right-origin images also reverse the horizontal order.

## CLI examples

```sh
picsetgo -o texture.png texture.tga
picsetgo -o texture.tga texture.png
picsetgo -tga-rle -o compressed.tga texture.png
```

## Export

Use `tga.Encode(w, img)` for uncompressed output. The writer uses 24-bit
BGR when the source reports that it is opaque and 32-bit BGRA with straight
alpha otherwise. Rows start at the top left. The TGA 2.0 footer allows
metadata detection even without a filename. Each dimension must fit in
16 bits. Palette, grayscale and high-precision inputs become 8-bit truecolor.

```go
err := picsetgo.Encode(w, img, "tga", &picsetgo.EncodeOptions{
    FormatOptions: &tga.EncodeOptions{RLE: true},
})
```

Import `github.com/rabenauge/picsetgo/formats/tga` for the typed options.
RLE packets contain up to 128 pixels and stay within a scanline.
Use [metadata transfer](../metadata/README.md) to carry supported fields
such as author, comments and software into the extension area.

## Limitations

The TGA decoder supports uncompressed and RLE-compressed color-mapped, truecolor,
and grayscale images. Color-mapped images currently support 8-bit pixel indices;
Huffman/delta-compressed TGA types 32/33 and interlaced images are not decoded
yet.

## Metadata

TGA supports raw and RLE color-mapped, truecolor and grayscale images. Supply
one string per comment line. Empty interior lines are preserved. Use `Remove`
to clear a field. The first edit that needs an extension adds the standard
495-byte area and, for original-format images, a TGA 2.0 footer. Palette,
raster and developer data retain their offsets. A newly created extension
marks standard declared alpha channels as straight alpha. If an 8-bit alpha
channel is present in the pixel or palette layout but the header declares
zero attribute bits, creating the extension requires fully opaque samples.
Existing extensions retain their attribute type. Edit `softwareVersion`
independently of `software` using two decimal places and an optional letter
such as `1.17b`. Both components of `pixelAspectRatio` must fit in 1..65535.
Nonstandard extension sizes are available as raw data. Legacy interleaved
images and legacy RLE repeats that span rows support reads and byte-exact
no-op updates. [Truevision TGA file format specification](https://raw.githubusercontent.com/DEAKSoftware/Truevision-TGA/master/truevision-tga.pdf)

See the [metadata adapter reference](../metadata/adapters.md) for field support and editing restrictions.
