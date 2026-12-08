# Basis Universal KTX2 fixtures

Khronos KTX-Software 4.4.2 encoded four raw mip levels per texture, starting at
12×8. For pixel coordinates `x,y` and mip level `l`, the source channels are
the low eight bits of these expressions, using the first one to four channels
as indicated by the filename.

```text
R = 21*x + 31*y + 135*l
G = 192 + 63*x - 9*y - 8*l
B = 193 - 13*x + 3*y + 70*l
A = 241 - 11*x - 27*y - 30*l
```

The command was `ktx create --testrun --raw --width 12 --height 8 --levels 4
--threads 1 --format FORMAT --encode CODEC`, followed by any options in the
table, the four raw files in descending size order and the destination.
The codecs were `basis-lz` and `uastc`.

| Channels | Input format | Additional options |
| --- | --- | --- |
| R | R8_UNORM | |
| RG | R8G8_UNORM | |
| RGB | R8G8B8_SRGB | |
| RGBA | R8G8B8A8_SRGB | `--zstd 3` for UASTC |
| RRRG | R8G8_UNORM | `--normal-mode --zlib 4` for UASTC |

For the R and RG files, the DFD primaries were set to unspecified. For
`uastc-rg.ktx2`, the DFD channel ID was set to 6 (UASTC_RG). These eight R,
RG, RGB and RGBA files pass `ktx validate --gltf-basisu`. The ninth file
exercises the RRRG layout and ZLIB allowed by the KTX2 container.

The SHA-256 digests in the test cover the concatenated output of
`ktx extract --raw --transcode rgba8 --level N FILE -` for levels 0 through 3.
