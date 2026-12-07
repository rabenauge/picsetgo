"""Optional offline reference generation; never invoked by the Go tests.

Requires Pillow 11.1.0 and amigainfo c61c7a0cc4f2cd1d61b4134669f6576b5afa36b2.
See README.md for source revisions, licenses and comparison conventions.
"""

import argparse
from pathlib import Path
import struct
import sys

from PIL import Image


def save_reference(image, path, check):
    if check:
        with Image.open(path) as existing:
            if existing.size != image.size or existing.convert("RGBA").tobytes() != image.tobytes():
                raise ValueError(f"reference pixel mismatch: {path}")
    else:
        image.save(path)
    print(path.name, image.size)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--amigainfo-source", type=Path, required=True,
                        help="src directory of the pinned amigainfo checkout")
    parser.add_argument("--check", action="store_true",
                        help="verify pixels without writing PNG files")
    args = parser.parse_args()
    sys.path.insert(0, str(args.amigainfo_source))
    from amigainfo import load, to_image

    base = Path(__file__).resolve().parent
    for name in ("makelink", "copying", "moving", "iconify"):
        obj = load((base / "amiga" / (name + ".info")).read_bytes())
        states = obj.newicon or obj.coloricon
        for state, selected in (("normal", False), ("selected", True)):
            source = getattr(states, state) or states.normal
            image = to_image(obj, selected=selected).convert("RGBA")
            raw = bytearray(image.tobytes())
            transparent = 0 if obj.newicon else source.transparent_color
            # amigainfo composites hidden RGB to zero. Restore the private
            # palette RGB using its independently decoded palette, so the
            # reference also checks straight-alpha storage at alpha zero.
            for offset in range(0, len(raw), 4):
                if raw[offset + 3] == 0:
                    raw[offset:offset + 3] = bytes(source.palette[transparent])
            image = Image.frombytes("RGBA", image.size, bytes(raw))
            save_reference(image, base / "amiga" / f"{name}.{state}.png", args.check)

    for name, codec in (("bc1-srgb", 1), ("bc2-unorm", 2), ("bc3-srgb", 3)):
        data = (base / "dds" / (name + ".dds")).read_bytes()
        height, width = struct.unpack_from("<II", data, 12)
        # Pillow 11.1 does not recognize every DXGI header variant. Invoke
        # its independent BCn raster decoder directly; retain the original
        # DX10 file unmodified, and do no sRGB transfer conversion.
        image = Image.frombytes("RGBA", (width, height), data[148:], "bcn",
                                (codec, f"BC{codec}"))
        if struct.unpack_from("<I", data, 144)[0] & 7 == 3:
            image.putalpha(255)
        save_reference(image, base / "dds" / f"{name}.reference.png", args.check)

    # This reference was already in Pillow's upstream corpus. Check it with
    # Pillow rather than replacing it with any output from picsetgo.
    with Image.open(base / "dds" / "legacy-dxt5.dds") as source:
        image = source.convert("RGBA")
    save_reference(image, base / "dds" / "legacy-dxt5.reference.png", True)


if __name__ == "__main__":
    main()
