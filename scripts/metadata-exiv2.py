"""Cross-check metadata-coverage.go JPEG samples with GExiv2 0.14 on Linux."""

import csv
import ctypes as c
import json
import os
import shutil
import subprocess
import sys
import tempfile
from contextlib import contextmanager
from pathlib import Path

g = c.CDLL("libgexiv2.so.2")
g.gexiv2_initialize()
P, S, I = c.c_void_p, c.c_char_p, c.c_int


def bind(name, result, *args):
    fn = getattr(g, name)
    fn.restype = result
    fn.argtypes = args
    return fn


new = bind("gexiv2_metadata_new", P)
open_path = bind("gexiv2_metadata_open_path", I, P, S, P)
save_file = bind("gexiv2_metadata_save_file", I, P, S, P)
set_tag = bind("gexiv2_metadata_set_tag_string", I, P, S, S)
get_tag = bind("gexiv2_metadata_get_tag_string", P, P, S)
unref = bind("g_object_unref", None, P)
free = bind("g_free", None, P)
free_vector = bind("g_strfreev", None, c.POINTER(S))


@contextmanager
def opened(file):
    m = new()
    try:
        if not open_path(m, os.fsencode(file), None):
            raise ValueError(file)
        yield m
    finally:
        unref(m)


def read(file):
    tags = {}
    with opened(file) as m:
        for std in ["exif", "iptc", "xmp"]:
            keys = bind(f"gexiv2_metadata_get_{std}_tags", c.POINTER(S), P)(m)
            i = 0
            while keys and keys[i]:
                ptr = get_tag(m, keys[i])
                tags[keys[i].decode()] = c.string_at(ptr).decode() if ptr else ""
                free(ptr)
                i += 1
            free_vector(keys)
    return tags


def write(file, tags):
    with opened(file) as m:
        for key, value in tags.items():
            if not set_tag(m, key.encode(), value.encode()):
                raise ValueError((key, value))
        if not save_file(m, os.fsencode(file), None):
            raise ValueError(file)


CONTROLS = {
    "Exif": ("Exif.Image.Artist", "authors", "-set-author"),
    "Iptc": ("Iptc.Application2.ObjectName", "title", "-set-title"),
    "Xmp": ("Xmp.dc.title", "title", "-set-title"),
}


def probe(cli, base, file, tag, value):
    # Force a rewrite of the same packet by editing an existing, distinct key.
    control, field, option = CONTROLS[tag.split(".")[0]]
    shutil.copyfile(base, file)
    write(file, {control: "Control", tag: value})
    before = read(file)
    if before.get(tag) != value:
        raise ValueError(before)
    info = json.loads(subprocess.check_output([cli, "-metadata-json", file]))
    fields = info["fields"]
    if fields.pop(field) != ["Control"]:
        raise ValueError(info)
    # The normalized API exposes GPS time as a clock and scalar
    # measurements as decimals. These reference inputs use whole units.
    expected = value
    if tag == "Exif.GPSInfo.GPSTimeStamp":
        expected = ":".join(f"{int(part.removesuffix('/1')):02d}" for part in value.split())
    if tag in {"Exif.GPSInfo.GPSSpeed", "Exif.Photo.DigitalZoomRatio"}:
        expected = value.removesuffix("/1")
    if tag == "Iptc.Application2.Subject":
        expected = value.removeprefix("IPTC:")
    if tag == "Xmp.photoshop.DateCreated":
        date, clock = value.replace("Z", "+00:00").split("T")
        if fields != {"dateCreated": [date], "timeCreated": [clock]}:
            raise ValueError((tag, fields))
    elif any(values != [expected] for values in fields.values()):
        raise ValueError((tag, fields))
    subprocess.run([cli, option, "Edited", file], stdout=subprocess.DEVNULL, check=True)
    after = read(file)
    if after[control] != before[control].replace("Control", "Edited"):
        raise ValueError(after)
    preserved = "yes" if after.get(tag) == value else "no"
    return ",".join(sorted(fields)) or "-", preserved


def native_tags(samples, report):
    report.writerow(["field", "EXIF", "IPTC", "XMP"])
    structural = {
        "Exif.Image.ExifTag", "Exif.Image.GPSTag", "Iptc.Application2.RecordVersion"
    }
    for field in sorted({p.stem.split("-", 1)[1] for p in samples.glob("*-*.jpg")}):
        row = [field]
        for standard in ("EXIF", "IPTC", "XMP"):
            path = samples / f"{standard}-{field}.jpg"
            if not path.exists():
                row.append("-")
                continue
            tags = read(path)
            names = sorted(tags.keys() - structural)
            if not names or not all(tags[key] for key in names):
                raise ValueError((path, tags))
            row.append(", ".join(names))
        report.writerow(row)


def main(cli, samples):
    with (samples / "tags.tsv").open("x") as out:
        native_tags(samples, csv.writer(out, delimiter="\t", lineterminator="\n"))
    with tempfile.TemporaryDirectory() as d, (samples / "probes.tsv").open("x") as out:
        report = csv.writer(out, delimiter="\t", lineterminator="\n")
        report.writerow(["tag", "value", "normalized", "preserved"])
        # Replay the first two columns of the saved report, ignoring prior results.
        for row in csv.DictReader(sys.stdin, delimiter="\t"):
            tag, value = row["tag"], row["value"]
            result = probe(cli, samples / "base.jpg", Path(d) / "test.jpg", tag, value)
            report.writerow([tag, value, *result])


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit("usage: metadata-exiv2.py CLI SAMPLES < probes.tsv")
    main(sys.argv[1], Path(sys.argv[2]))
