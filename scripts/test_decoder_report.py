import unittest

from decoder_memory import report as memory_report

from decoder_report import combine, paired, PEERS
from decoder_history import align, report as history


def sample(psg, native, status="ok"):
    row = dict(suite="corpus", format="png", sha256="digest",
               bytes="512", width="10", height="10", frames="1", picsetgo_ns=str(psg))
    for engine in PEERS:
        row[engine + "_status"] = status
        row[engine + "_ns"] = str(native)
        row[engine + "_loader"] = "Magick7Buffer"
        row[engine + "_mae"] = "0.001"
    return row


class DecoderReportTest(unittest.TestCase):
    def test_memory_summary(self):
        row = dict(sample(1, 1), allocated_bytes="900", allocations="19")
        other = dict(row, allocated_bytes="1100", allocations="21", sha256="largest")
        photo = dict(row, suite="photo", allocated_bytes="1500")
        summary = memory_report([row, other, photo])
        self.assertIn("| png | 2 | 1,000.0 | 20.0 | 1,100 | 10 × 10 · `largest` |", summary)
        self.assertIn("| png | 10 × 10 | 1,500 | 19 | 15.00 |", summary)
        with self.assertRaises(ValueError):
            memory_report([photo])

    def test_peak_summary(self):
        row = dict(sample(1, 1), allocated_bytes="900", allocations="19", peak_rss_kib="6000")
        other = dict(row, allocated_bytes="100", peak_rss_kib="8000", sha256="largest")
        summary = memory_report([row, other, dict(row, suite="photo")])
        self.assertIn("| png | 7,000.0 | 8,000 | 10 × 10 · `largest` |", summary)
        self.assertIn("| png | 10 × 10 | 6,000 |", summary)

    def test_paired_ratios_exclude_mismatches(self):
        rows = [sample(1000, 9000), sample(4000, 4000), sample(5000, 10000),
                sample(1, 200000, "pixels")]
        self.assertEqual(paired(rows, "vips"), "9.00 · 2.00× · 3†")
        self.assertEqual(paired(rows[-1:], "qt"), "—")

    def test_median_and_unstable(self):
        passes = [[sample(2000, 3000)], [sample(1000, 5000)], [sample(9000, 4000)]]
        passes[0][0]["qt_status"] = "dimensions"
        row, = combine(passes)
        self.assertEqual(row["picsetgo_ns"], "2000")
        self.assertEqual(row["magick_ns"], "4000")
        self.assertEqual(row["qt_ns"], "-")
        self.assertEqual(row["qt_status"], "unstable")

    def test_require_matching_inputs(self):
        a = sample(10, 20)
        for group in ([[a], [a], []], [[a], [a], [dict(a, sha256="different")]], [[a], [a]]):
            with self.assertRaises(ValueError):
                combine(group)


class DecoderHistoryTest(unittest.TestCase):
    def test_alignment_and_paired_speedup(self):
        first = sample(1000, 1000)
        second = dict(sample(3000, 2000, "pixels"), sha256="other")
        new = dict(first, picsetgo_ns="500", vips_ns="1500")
        rows = list(history([[first, second], [second, new]]))
        self.assertIn("| png | 2 | 2.00 | 1.75 | -12.5% |", rows)
        self.assertIn("1.00 → 1.50 · 3.00× · 1†", "\n".join(rows))

    def test_three_snapshots(self):
        data = [[dict(sample(ns, 500000), suite="photo")] for ns in (500000, 250000, 300000)]
        self.assertIn("| png | 0.500 | 0.250 | 0.300 | -40.0% | +20.0% |", list(history(data)))

    def test_reject_incomparable_history(self):
        a = sample(1000, 2000)
        for changes in ({"sha256": "other"}, {"width": "11"}, {"frames": "2"},
                        {"qt_status": "pixels"}, {"qt_loader": "other"},
                        {"magick_mae": "0.002"}, {"picsetgo_ns": "0"}):
            with self.assertRaises(ValueError):
                align([[a], [dict(a, **changes)]])
        for bad in ([], [a, a], [a, dict(a, sha256="new")]):
            with self.assertRaises(ValueError):
                align([[a], bad])


if __name__ == "__main__":
    unittest.main()
