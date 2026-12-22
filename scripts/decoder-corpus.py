"""Collect successful byte-decoder fixtures from the Go suite using a temporary overlay."""
import json
from pathlib import Path
import re
import subprocess
import sys
import tempfile

root = Path(__file__).resolve().parents[1]
corpus = Path(sys.argv[1]).resolve()
corpus.mkdir(mode=0o700)
signature = re.compile(
    r"(?m)^(func \([^)]+\) Decode\((\w+) \[\]byte\) )"
    r"\((?:_ )?\*picsetgo.Image, (err )?error\) \{"
)


def instrument(match):
    err = "err" if match[3] else "auditErr"
    return (match[1] + "(_ *picsetgo.Image, " + err + " error) {\n"
            f"\tdefer picsetgo.CaptureForAudit({match[2]}, &{err})\n")


with tempfile.TemporaryDirectory() as work:
    overlay = {}
    for path in sorted(root.glob("formats/*/*.go")):
        if path.name.endswith("_test.go"):
            continue
        body, n = signature.subn(instrument, path.read_text())
        if n:
            temp = Path(work, f"capture{len(overlay)}.go")
            temp.write_text(body)
            overlay[str(path)] = str(temp)
    capture = Path(work, "capture.go")
    capture.write_text('''package picsetgo

import ("crypto/sha256"; "fmt"; "os"; "path/filepath")

func CaptureForAudit(data []byte, err *error) {
    if *err != nil || len(data) == 0 || len(data) > 8<<20 { return }
    file := filepath.Join(''' + json.dumps(str(corpus)) + ''',fmt.Sprintf("%x",sha256.Sum256(data)))
    if err := os.WriteFile(file, data, 0600); err != nil { panic(err) }
}
''')
    overlay[str(root / "capture_audit.go")] = str(capture)
    config = Path(work, "overlay.json")
    config.write_text(json.dumps({"Replace": overlay}))
    subprocess.run(["go", "test", "-count=1", "-overlay", str(config),
                    *sys.argv[2:], "./..."], cwd=root, check=True)

# The BLP tests exercise mip levels separately. Include the two-level
# indexed BLP2 layout from formats/blp/decoder_test.go for the byte API.
blp = bytearray(1183)
blp[:4] = b"BLP2"
for offset, value in ((4, 1), (8, 1), (12, 4), (16, 1), (20, 1179),
                      (24, 1172), (84, 4), (88, 2)):
    blp[offset:offset + 4] = value.to_bytes(4, "little")
blp[148:156] = bytes([30, 20, 10, 0, 40, 50, 60, 0])
blp[1172] = 1
(corpus / "indexed.blp").write_bytes(blp)
