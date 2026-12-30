# Amiga Workbench icons

[Documentation](../../README.md) · [Format support](../README.md)

<!-- formats: amigaicon -->

| Operation | Support |
| --- | --- |
| Input | Amiga Workbench icons (`.info`) in classic, NewIcon, GlowIcon, OS4 ARGB and PNG variants |
| Output | AmigaOS 4 ARGB Workbench icons (`.info`) with transparency |

## Reading and writing

PicSetGo reads and writes native AmigaOS 4 ARGB icons in Pure Go. It also
imports PNG-based Workbench icons identified by a valid `icOn` chunk or two
consecutive PNG streams.

```sh
picsetgo -o preview.png icon.info
picsetgo -o new-icon.info drawing.png
```

Export creates an ARGB Workbench project icon with a classic planar fallback.
Dimensions are 1–256 pixels per axis and channels are stored at 8 bits,
including partial alpha. An imported ARGB or PNG icon's selected state is
carried over when exporting to `.info`. Both states must have the same
dimensions. For PNG output, PicSetGo writes the primary image.

The Go API exposes the optional selected state through
`amigaicon.IconMetadata.Selected` on the decoded image's `Hardware` field.
Pass `*amigaicon.OS4EncodeOptions` as `EncodeOptions.FormatOptions` to supply
a selected image explicitly. PicSetGo generates the Workbench project
properties for each export.

The Amiga icon decoder supports classic DiskObject/Intuition Image, NewIcon
ToolTypes and OS 3.5 GlowIcon (`FORM ICON` / `FACE` / `IMAG`) color images.
It prefers ARGB, then GlowIcon, NewIcon and classic imagery. If a preferred
representation is damaged, it falls back with a warning when another remains usable.
Extensions are located through serialized DiskObject sections, including
DrawerData, image states, DefaultTool, ToolTypes, ToolWindow and DrawerData2;
marker-like bytes inside raster or string contents are not treated as icons.

NewIcons support per-string 7-bit encoding, zero runs, private RGB palettes,
index-zero transparency, dimensions up to 93x93 and up to 512 stored palette
entries for extended-palette compatibility. Residual line bits are discarded
as in the AROS reader. GlowIcons support 1..8-bit compressed samples,
uncompressed byte indices, raw/compressed RGB palettes, per-image transparent
indices and palette inheritance between normal and selected images. Both
return their own color-image dimensions and preserve transparency in PNG.

Normal and selected states are Workbench alternatives and leave `Frames` empty.
The normal image is returned when usable. A selected image can be used as fallback.
Metadata includes `variant` (`classic`, `newicon`, `glowicon`, `argb`, `pngicon`),
color-image `imageCount`, `selectedImage`, `depth` and `colors` as applicable.
The DiskObject `type` metadata now reads the correct header field.

Classic Workbench colors depend on the screen palette. PicSetGo displays classic
images with a fixed Workbench-like palette.

## Metadata

The `metadata/amigaicon` adapter reads the serialized Workbench sections
without rendering images. `Previews` lists normal and selected representations,
including classic fallbacks. NewIcon data spans ToolTypes records, so these
entries omit the byte range. `Retro` reports the platform and gadget size.

For DiskObjects, `Fields` includes `iconType`, `stackSize`, saved positions,
`defaultTool`, `toolWindow` and ordinary `toolTypes` when present. Tool
strings use ISO-8859-1. The native tool data retains the original strings
and NewIcon image records. Inspection allows 65,536 ToolTypes and 16 MiB of
serialized tool data.

Use `Set` for `positionX` and `positionY` from −2147483647 to 2147483647
pixels. `Remove` restores the Workbench no-position marker for that axis.
`stackSize` accepts `Set` with an unsigned 32-bit byte count. These edits
replace only the specified header words and reject ambiguous image pointers
into the header. Tool strings and icon types are
read-only. PNG-based icons support inspection only. Checksummed `icOn`
payloads are retained in `Native` up to 16 MiB in total.
