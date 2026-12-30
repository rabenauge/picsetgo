"""Summarize allocation medians from the PicSetGo memory driver."""
import csv
import sys
from collections import defaultdict
from statistics import median


def report(rows):
    groups = defaultdict(list)
    photos = []
    for row in rows:
        if row["suite"] == "corpus":
            groups[row["format"]].append(row)
        elif row["suite"] == "photo":
            photos.append(row)
        else:
            raise ValueError("unknown input suite")
    if not groups:
        raise ValueError("empty decoder corpus")
    lines = [
        "# Decoder memory use",
        "",
        f"{sum(map(len, groups.values())):,} corpus inputs across {len(groups)} decoders.",
        "Values cover Go heap allocations per full decode after warm-up.",
        "Each input contributes its median from the repeated calls.",
        "These counters exclude native allocations, peak RSS and input file reads.",
        "",
        "## Test corpus",
        "",
        "Sizes and contents differ across formats. The largest allocation column",
        "shows the highest per-input median for each decoder.",
        "",
        "| Format | Files | Median B/op | Median allocs/op | Largest B/op | Largest input by allocation |",
        "|---|---:|---:|---:|---:|---|",
    ]
    for name, items in sorted(groups.items()):
        largest = max(items, key=lambda x: int(x["allocated_bytes"]))
        size = median(int(x["allocated_bytes"]) for x in items)
        count = median(int(x["allocations"]) for x in items)
        lines.append(f"| {name} | {len(items)} | {size:,} | {count:,} | "
                     f"{int(largest['allocated_bytes']):,} | {largest['width']} × {largest['height']} "
                     f"· `{largest['sha256'][:12]}` |")
    if photos:
        lines.extend(["", "## Fixed photo workloads", "",
                      "| Format | Dimensions | B/op | allocs/op | B/pixel |",
                      "|---|---|---:|---:|---:|"])
        for row in photos:
            size = int(row["allocated_bytes"])
            pixels = int(row["width"]) * int(row["height"])
            lines.append(f"| {row['format']} | {row['width']} × {row['height']} | "
                         f"{size:,} | {int(row['allocations']):,} | {size / pixels:.2f} |")
    if "peak_rss_kib" in next(iter(groups.values()))[0]:
        lines.extend(["", "## Peak resident memory", "",
                      "One cold decode per input in a fresh Linux process. VmHWM includes",
                      "the runtime, shared libraries, input, decoder and output raster.",
                      "Small differences can reflect page accounting and runtime noise.", "",
                      "| Format | Median peak KiB | Largest peak KiB | Input with largest peak |",
                      "|---|---:|---:|---|"])
        for name, items in sorted(groups.items()):
            peaks = [int(x["peak_rss_kib"]) for x in items]
            largest = items[peaks.index(max(peaks))]
            lines.append(f"| {name} | {median(peaks):,} | {max(peaks):,} | "
                         f"{largest['width']} × {largest['height']} · `{largest['sha256'][:12]}` |")
        if photos:
            lines.extend(["", "### Photo peaks", "",
                          "| Format | Dimensions | Peak KiB |", "|---|---|---:|"])
            for row in photos:
                lines.append(f"| {row['format']} | {row['width']} × {row['height']} | "
                             f"{int(row['peak_rss_kib']):,} |")
    return "\n".join(lines)


if __name__ == "__main__":
    with open(sys.argv[1], newline="", encoding="utf-8") as source:
        print(report(csv.DictReader(source, delimiter="\t")))
