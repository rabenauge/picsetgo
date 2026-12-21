# GIF animation fixtures

These are original synthetic fixtures made for Picsetgo under the repository's
MIT license. They are encoded by Pillow 11.1.0, independently of Go's GIF codec
and Picsetgo. Normal tests read the committed files and need no Python, Pillow,
external tools or network access.

Run `python3 testimgs/gif/generate.py` from the repository root to regenerate
all three files. The generator also decodes the valid fixtures with Pillow's
compositor and checks every displayed pixel against hand-written grids.
Invisible RGB is ignored; alpha and every visible RGB value are checked.

Both valid GIFs have a 4x3 logical screen and four frames:

| File | Delays (centiseconds) | Disposal methods | Loop count |
| --- | --- | --- | --- |
| `disposal-opaque.gif` | 3, 7, 11, 13 | None, Previous, Background, None | 2 (three plays) |
| `disposal-transparent.gif` | 2, 5, 9, 17 | None, Background, Previous, None | No loop extension (one play) |

The opaque fixture uses global background index 2 (green), red persistent
pixels, a yellow local-palette overlay, and blue/black offset rectangles. It
distinguishes restoring the previous canvas from leaving an overlay in place,
and restoring the global background from clearing to transparent or black.
Tests play two consecutive cycles to check stale pixels across loop boundaries.

The transparent fixture keeps a red pixel through a transparent gap in a local
palette, clears the entire offset rectangle with Background disposal, and
removes a temporary blue pixel with Previous disposal. This detects both
incorrect transparent-pixel replacement and pixel trails after GIF export.

`trailing-second-frame.gif` is deliberately malformed. Pillow encodes two
samples in its second frame, then the generator changes only that frame's
descriptor width from two to one. Go's strict decoder reports excess image
data after reading a valid first frame. Picsetgo's existing compatibility
policy recovers only the first frame, with a warning; it does not recover the
complete animation. Every incomplete prefix of the valid opaque animation is
also tested separately, so truncation of later frames cannot silently succeed.

`formats/gif/animation_fixtures_test.go` checks literal raw-frame pixels,
offsets, palettes, delays, displayed/composited pixels before and after export,
looping, input ownership, byte/reader/file entry points, and compatibility
handling. The [CLI test](../../cmd/picsetgo/gif_animation_test.go) checks that playback metadata
survives JSON inspection as numeric arrays and palette entries.
