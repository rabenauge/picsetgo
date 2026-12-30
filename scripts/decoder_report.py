"""Join matching benchmark passes and report per-input, paired decoder timings."""
import argparse
import csv
from collections import defaultdict
from contextlib import ExitStack
from itertools import zip_longest
from pathlib import Path
from statistics import median

PEERS = ("magick", "vips", "qt")
IDENTITY = ("suite", "format", "sha256", "bytes", "width", "height", "frames")


def combine(passes):
    if not passes or len(passes) % 2 == 0:
        raise ValueError("use an odd number of benchmark passes")
    result = []
    for line, group in enumerate(zip_longest(*passes), 2):
        if None in group or any(len({row[k] for row in group}) != 1 for k in IDENTITY):
            raise ValueError(f"input mismatch at line {line}")
        row = group[0].copy()
        for engine in ("picsetgo", *PEERS):
            ns = engine + "_ns"
            if engine in PEERS:
                status, loader, mae = (engine + "_" + k for k in ("status", "loader", "mae"))
                if len({(r[status], r[loader]) for r in group}) != 1:
                    row[status], row[loader], row[ns], row[mae] = "unstable", "", "", ""
                    continue
                if row[mae]:
                    row[mae] = f"{max(float(r[mae]) for r in group):.3f}"
                if row[status] != "ok":
                    row[ns] = ""
                    continue
            values = [int(r[ns]) for r in group]
            if min(values) <= 0:
                raise ValueError(f"invalid {engine} time at line {line}")
            row[ns] = str(median(values))
        result.append({k: v or "-" for k, v in row.items()})
    if not result:
        raise ValueError("empty benchmark")
    return result


def matches(row, engine):
    return row[engine + "_status"] == "ok"


def mark(rows, engine):
    return "†" if engine == "vips" and any("Magick" in r["vips_loader"] for r in rows) else ""


def paired(rows, engine):
    valid = [r for r in rows if matches(r, engine)]
    if not valid:
        return "—"
    times = [int(r[engine + "_ns"]) for r in valid]
    ratio = median(t / int(r["picsetgo_ns"]) for t, r in zip(times, valid))
    return f"{median(times)/1000:,.2f} · {ratio:.2f}× · {len(valid)}{mark(valid, engine)}"


def report(rows):
    corpus = defaultdict(list)
    photos = defaultdict(list)
    for row in rows:
        if row["suite"] == "photo":
            photos[row["width"] + " × " + row["height"]].append(row)
        else:
            corpus[row["format"]].append(row)
    paired_formats = {r["format"] for r in rows if any(matches(r, e) for e in PEERS)}
    yield "# Decoder comparison"
    yield ""
    yield (f"Measured {len(rows):,} inputs across {len(corpus)} corpus decoders. "
           f"{len(paired_formats)} formats had at least one comparable result in either workload.")
    yield ""
    yield ("Lower times are better. A dash means no comparable result. "
           "† marks libvips cells that include an ImageMagick fallback.")
    for size, group in photos.items():
        yield ""
        yield f"## Photo at {size} in milliseconds"
        yield ""
        yield "| Format | PicSetGo | ImageMagick | libvips | Qt |"
        yield "|---|---:|---:|---:|---:|"
        for r in sorted(group, key=lambda x: x["format"]):
            cells = [r["format"], f'{int(r["picsetgo_ns"])/1e6:.3f}']
            for e in PEERS:
                cells.append(f'{int(r[e+"_ns"])/1e6:.3f}' + mark([r], e) if matches(r, e) else "—")
            yield "| " + " | ".join(cells) + " |"
    yield ""
    yield "## Test corpus in microseconds"
    yield ""
    yield ("PicSetGo shows the median for all files in each row. Each peer cell shows "
           "**median µs · median speedup of PicSetGo · matched files**. "
           "The speedup is the median of peer time divided by PicSetGo time on each matching file. "
           "Above 1× favors PicSetGo. Different peers can match different subsets.")
    yield ""
    yield "| Decoder | Files | PicSetGo | ImageMagick | libvips | Qt |"
    yield "|---|---:|---:|---:|---:|---:|"
    for name, group in sorted(corpus.items()):
        psg = median(int(r["picsetgo_ns"]) for r in group) / 1000
        cells = [name, str(len(group)), f"{psg:,.2f}"] + [paired(group, e) for e in PEERS]
        yield "| " + " | ".join(cells) + " |"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path, help="output path without .tsv or .md")
    parser.add_argument("passes", type=Path, nargs="+")
    args = parser.parse_args()
    with ExitStack() as stack:
        inputs = [csv.DictReader(stack.enter_context(p.open()), delimiter="\t") for p in args.passes]
        rows = combine(inputs)
    with args.output.with_suffix(".tsv").open("w") as out:
        writer = csv.DictWriter(out, fieldnames=rows[0], delimiter="\t", lineterminator="\n")
        writer.writeheader()
        writer.writerows(rows)
    args.output.with_suffix(".md").write_text("\n".join(report(rows)) + "\n")


if __name__ == "__main__":
    main()
