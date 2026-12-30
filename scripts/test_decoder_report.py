import unittest

from decoder_report import combine, paired, PEERS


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


if __name__ == "__main__":
    unittest.main()
