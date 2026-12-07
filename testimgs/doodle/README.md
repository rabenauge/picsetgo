# Doodle reference cases

The 24 `.dd` files are the `c64.doodle` entries extracted from
`formats/c64bitmap/testdata/ts-c64-bitmap.json.gz` in the developer handoff
`picsetgo-developer-handoff-20261109T211307Z`.

Each file contains the original 9218 Doodle bytes and can be opened directly.
`manifest.json` records the original case names, filenames and SHA-256 hashes:

- `dataSHA256`: the encoded file bytes, to detect changes to the reference file.
- `indicesSHA256`: the original 64000 expected native color indices, in row-major
  order (320×200), to verify decoding and roundtrip export.

Both hashes were calculated from the supplied reference data, independently of
the Go decoder. Filenames replace slashes in the original case name with hyphens
and use lowercase letters.

From the repository root, try:

```sh
go run ./cmd/picsetgo -o /tmp/doodle.png testimgs/doodle/c64-vicii-hires-bitmap-rgb.dd
go test -count=1 ./formats/doodle
```

These are reference-implementation comparisons, supplemented by independently
specified screen/bitmap offsets and malformed-input tests in [`codec_test.go`](../../formats/doodle/codec_test.go).
