"""Compare archived decoder_report.py TSVs on the same verified inputs."""
import argparse
import csv
from collections import defaultdict
from pathlib import Path
from statistics import median

from decoder_report import IDENTITY, PEERS, mark, matches


def index(rows):
    result = {}
    for row in rows:
        key = tuple(row[k] for k in IDENTITY)
        if key in result:
            raise ValueError(f"duplicate input {key}")
        for engine in ("picsetgo", *PEERS):
            if engine == "picsetgo" or matches(row, engine):
                if int(row[engine + "_ns"]) <= 0:
                    raise ValueError(f"invalid {engine} time for {key}")
        result[key] = row
    if not result:
        raise ValueError("empty benchmark")
    return result


def align(snapshots):
    """Align by workload and digest, rejecting changes to peer validation."""
    oldest, *later = [index(rows) for rows in snapshots]
    for other in later:
        if other.keys() != oldest.keys():
            raise ValueError("different benchmark inputs or output dimensions")
    aligned = []
    for key, row in oldest.items():
        group = [row] + [other[key] for other in later]
        for engine in PEERS:
            for field in ("status", "loader", "mae"):
                name = engine + "_" + field
                if any(r[name] != row[name] for r in group[1:]):
                    raise ValueError(f"{name} changed for {key}")
        aligned.append(group)
    return aligned


def timing(group, engine, column):
    return median(int(series[column][engine + "_ns"]) for series in group)


def change(now, before):
    return f"{100 * (now / before - 1):+.1f}%"


def peer_cell(group, engine, photo):
    valid = [series for series in group if matches(series[-1], engine)]
    if not valid:
        return "—"
    old = timing(valid, engine, 0)
    now = timing(valid, engine, -1)
    latest = [s[-1] for s in valid]
    note = mark(latest, engine)
    if photo:
        return f"{old/1e6:.3f} → {now/1e6:.3f}{note}"
    ratio = median(int(r[engine + "_ns"]) / int(r["picsetgo_ns"]) for r in latest)
    return f"{old/1000:,.2f} → {now/1000:,.2f} · {ratio:.2f}× · {len(valid)}{note}"


def table(columns, rows):
    yield "| " + " | ".join(columns) + " |"
    yield "|---|" + "---:|" * (len(columns) - 1)
    for row in rows:
        yield "| " + " | ".join(row) + " |"


def report(snapshots):
    groups = defaultdict(lambda: defaultdict(list))
    for series in align(snapshots):
        row = series[0]
        size = (int(row["width"]), int(row["height"])) if row["suite"] == "photo" else ()
        groups[size][row["format"]].append(series)

    labels = ["Original", "Previous", "Current"] if len(snapshots) == 3 else ["Original", "Current"]
    yield "## Reading the comparison tables"
    yield ""
    yield "Negative changes mean shorter decode times. Percentages use unrounded medians."
    yield "Peer times run from original to current. A dash means no comparable result."
    yield "† marks libvips measurements that include an ImageMagick fallback."
    for size in sorted(groups, key=lambda s: (not s, s)):
        photo = bool(size)
        title = f"Photo at {size[0]} × {size[1]} in milliseconds" if photo else "Test corpus in microseconds"
        yield ""
        yield f"## {title}"
        yield ""
        history, peers = [], []
        for name, group in sorted(groups[size].items()):
            times = [timing(group, "picsetgo", i) for i in range(len(labels))]
            values = [f"{t/1e6:.3f}" if photo else f"{t/1000:,.2f}" for t in times]
            prefix = [name] if photo else [name, str(len(group))]
            history.append(prefix + values + [change(times[-1], t) for t in times[:-1]])
            cells = [peer_cell(group, e, photo) for e in PEERS]
            if any(cell != "—" for cell in cells):
                peers.append([name, values[-1], *cells])
        yield "### PicSetGo"
        yield ""
        prefix = ["Format"] if photo else ["Decoder", "Files"]
        yield from table(prefix + labels + ["vs " + label.lower() for label in labels[:-1]], history)
        if peers:
            yield ""
            yield "### Matched peer results"
            yield ""
            if not photo:
                yield "Each peer cell gives **old → current µs · current ratio · matched files**."
                yield "The ratio is the median of peer time divided by PicSetGo time on each"
                yield "matched input. Above 1× favors PicSetGo. PicSetGo's time column covers"
                yield "all files, including those with no peer match. Only decoders with at"
                yield "least one matched input appear below."
                yield ""
            yield from table(["Format", "PicSetGo now", "ImageMagick", "libvips", "Qt"], peers)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("snapshots", type=Path, nargs="+", help="two or three TSVs, oldest first")
    args = parser.parse_args()
    if len(args.snapshots) not in (2, 3):
        parser.error("expected two or three snapshots")
    snapshots = []
    for path in args.snapshots:
        with path.open() as f:
            snapshots.append(list(csv.DictReader(f, delimiter="\t")))
    try:
        print("\n".join(report(snapshots)))
    except (ValueError, KeyError) as err:
        parser.error(str(err))


if __name__ == "__main__":
    main()
