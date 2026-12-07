"""Regenerate the original GIF fixtures and verify literal playback expectations.

Requires Pillow 11.1.0; normal Go tests need no Python dependencies.
Run from any directory: python3 testimgs/gif/generate.py
"""

from pathlib import Path

from PIL import GifImagePlugin, Image


BASE = Path(__file__).resolve().parent
PALETTE = [0, 0, 0, 240, 20, 30, 20, 210, 40, 30, 60, 230]
LOCAL = [0, 0, 0, 250, 220, 10, 20, 210, 40, 30, 60, 230]
COLORS = {
    ".": (0, 0, 0, 0), "K": (0, 0, 0, 255),
    "R": (240, 20, 30, 255), "G": (20, 210, 40, 255),
    "B": (30, 60, 230, 255), "Y": (250, 220, 10, 255),
}


def indexed(size, pixels, palette=PALETTE):
    im = Image.new("P", size)
    im.putpalette(palette)
    im.putdata(pixels)
    return im


def write(name, frames, expected, *, transparent=False, loop=None):
    info = {"background": 0 if transparent else 2, "optimize": False}
    if transparent:
        info["transparency"] = 0
    if loop is not None:
        info["loop"] = loop
    header, _ = GifImagePlugin.getheader(indexed((4, 3), [0] * 12), info=info)
    data = b"".join(header)
    for pixels, size, offset, disposal, delay, local in frames:
        params = {"disposal": disposal, "duration": delay * 10,
                  "include_color_table": local}
        if transparent:
            params["transparency"] = 0
        frame = indexed(size, pixels, LOCAL if local else PALETTE)
        data += b"".join(GifImagePlugin.getdata(frame, offset=offset, **params))
    path = BASE / name
    path.write_bytes(data + b";")
    # Pillow's independent compositor must agree with the hand-written grids.
    with Image.open(path) as source:
        assert source.n_frames == len(expected)
        for i, rows in enumerate(expected):
            source.seek(i)
            want = [COLORS[c] for row in rows for c in row]
            got = list(source.convert("RGBA").getdata())
            # Ignore invisible RGB, which is unspecified for GIF transparency.
            got = [p if p[3] else (0, 0, 0, 0) for p in got]
            assert got == want, (name, i, got, want)
    print(name, len(data) + 1, "bytes")


# None keeps red; Previous removes the yellow overlay; Background then clears
# only the blue rectangle to the nonzero global background index (green).
write("disposal-opaque.gif", [
    ([1] * 12, (4, 3), (0, 0), 1, 3, False),
    ([1, 1], (2, 1), (1, 1), 3, 7, True),
    ([3, 3], (1, 2), (0, 0), 2, 11, False),
    ([0], (1, 1), (3, 2), 1, 13, False),
], [
    ["RRRR", "RRRR", "RRRR"],
    ["RRRR", "RYYR", "RRRR"],
    ["BRRR", "BRRR", "RRRR"],
    ["GRRR", "GRRR", "RRRK"],
], loop=2)

# A transparent local-palette pixel must retain the existing red pixel.
# Background clears the complete offset rectangle, including transparent gaps.
write("disposal-transparent.gif", [
    ([1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0], (4, 3), (0, 0), 1, 2, False),
    ([0, 1], (2, 1), (0, 0), 2, 5, True),
    ([3], (1, 1), (2, 1), 3, 9, False),
    ([2], (1, 1), (3, 2), 1, 17, False),
], [
    ["R...", "....", "...."],
    ["RY..", "....", "...."],
    ["....", "..B.", "...."],
    ["....", "....", "...G"],
], transparent=True)

# Deliberately inconsistent second-frame width: Pillow emits two samples,
# while the descriptor asks for one. This reaches Go's excess-image-data
# compatibility path only after it has already decoded a complete first frame.
header, _ = GifImagePlugin.getheader(indexed((4, 3), [0] * 12),
                                    info={"loop": 2, "optimize": False})
first = b"".join(GifImagePlugin.getdata(indexed((4, 3), [1] * 12),
                                       disposal=1, duration=30))
second = bytearray(b"".join(GifImagePlugin.getdata(indexed((2, 1), [3, 3]),
                                                offset=(1, 1), disposal=2,
                                                duration=70)))
assert second[:3] == b"!\xf9\x04" and second[8] == ord(",")
assert second[13:15] == b"\x02\x00"
second[13:15] = b"\x01\x00"
path = BASE / "trailing-second-frame.gif"
path.write_bytes(b"".join(header) + first + second + b";")
print(path.name, path.stat().st_size, "bytes (intentionally malformed)")
