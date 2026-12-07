#!/usr/bin/env python3
"""Download the pinned RAW corpus or check its independent ExifTool extractions."""
import argparse
import hashlib
import json
from pathlib import Path
import shutil
import subprocess
import tempfile
from urllib.request import urlopen


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def acquire(row, dest, download):
    if not dest.exists() and download:
        # Keep a partial download from masking a failed fetch on the next run.
        with tempfile.NamedTemporaryFile(dir=dest.parent, delete=False) as out:
            partial = Path(out.name)
        try:
            with urlopen(row["url"], timeout=120) as source, partial.open("wb") as out:
                shutil.copyfileobj(source, out)
            if digest(partial) != row["sha256"]:
                raise ValueError(f"{dest.name}: downloaded SHA-256 differs from manifest")
            partial.rename(dest)
        finally:
            partial.unlink(missing_ok=True)
    if digest(dest) != row["sha256"]:
        raise ValueError(f"{dest.name}: original SHA-256 differs from manifest")


def extract(exiftool, dest, ref):
    if ref["encoding"] == "rgb":
        # ExifTool exposes Mamiya's uncompressed RGB pages through TIFF tags.
        group = ref["tag"].split(":")[0]
        tags = ["ImageWidth", "ImageHeight", "StripOffsets", "StripByteCounts"]
        values = subprocess.check_output(
            [exiftool, "-n", "-s3", *[f"-{group}:{tag}" for tag in tags], dest]
        ).split()
        width, height, offset, size = map(int, values)
        if (width, height, offset, size) != (
            ref["width"], ref["height"], ref["offset"], ref["bytes"]
        ) or size != 3 * width * height:
            raise ValueError(f"{dest.name}: RGB strip geometry differs")
        with dest.open("rb") as source:
            source.seek(offset)
            return source.read(size)
    return subprocess.check_output([exiftool, "-b", "-" + ref["tag"], dest])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path, help="directory for external RAW originals")
    parser.add_argument("--download", action="store_true", help="fetch missing originals")
    parser.add_argument("--exiftool", metavar="PATH", help="repeat reference extraction")
    args = parser.parse_args()
    args.directory.mkdir(parents=True, exist_ok=True)
    rows = json.loads(Path(__file__).with_name("references.json").read_text())
    for row in rows:
        dest = args.directory / row["file"]
        acquire(row, dest, args.download)
        if args.exiftool:
            for role in ("preview", "thumbnail"):
                ref = row[role]
                data = extract(args.exiftool, dest, ref)
                if len(data) != ref["bytes"] or hashlib.sha256(data).hexdigest() != ref["sha256"]:
                    raise ValueError(f"{dest.name}: {ref['tag']} differs")
                if "offset" in ref:
                    with dest.open("rb") as source:
                        source.seek(ref["offset"])
                        if source.read(len(data)) != data:
                            raise ValueError(f"{dest.name}: {ref['tag']} differs at pinned offset")
        print(f"{row['file']}  {row['model']}", flush=True)


if __name__ == "__main__":
    main()
