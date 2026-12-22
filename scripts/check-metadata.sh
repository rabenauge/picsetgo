#!/bin/sh
set -eu

cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
for audit in coverage roundtrip; do
    "${GO:-go}" run "./scripts/metadata-$audit.go" > "$tmp/$audit.tsv"
    diff -u "docs/verification/2026-12-22-metadata-$audit.tsv" "$tmp/$audit.tsv"
done
"${GO:-go}" run ./scripts/metadata-coverage.go -transfer > "$tmp/transfer.tsv"
diff -u docs/verification/2026-12-22-metadata-transfer.tsv "$tmp/transfer.tsv"
