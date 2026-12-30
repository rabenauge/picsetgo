#!/usr/bin/env bash
# Build the two revisions before timing them. Alternate the order on one host.
set -euo pipefail

go_cmd=${GO:-go}
dir=${BENCH_DIR:-build/benchmarks}
count=${BENCHCOUNT:-3}
if ! [[ "$count" =~ ^[1-9][0-9]*$ ]]; then
    echo 'BENCHCOUNT must be a positive integer' >&2
    exit 2
fi
root=$PWD
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
mkdir -p "$dir" "$tmp/reference"
ref=$(git rev-parse --verify --end-of-options "${BENCH_REF:-HEAD}^{commit}")
git archive "$ref" | tar -x -C "$tmp/reference"
echo "Reference $ref"
(cd "$tmp/reference" && "$go_cmd" test -c -o "$tmp/base" ./internal/benchmarks)
"$go_cmd" test -c -o "$tmp/current" ./internal/benchmarks
measure() {
    local tree=$1 binary=$2 output=$3
    (cd "$tree/internal/benchmarks" &&
        "$tmp/$binary" -test.run='^$' -test.bench="^Benchmark(Decode|Encode|Preview|Metadata)$/${BENCH_FILTER:-.}" \
            -test.cpu=1 -test.benchmem -test.benchtime="${BENCHTIME:-300ms}") >> "$tmp/$output.txt" ||
        { tail -30 "$tmp/$output.txt" >&2; return 1; }
}
for ((i=1; i<=count; i++)); do
    echo "Benchmark pair $i/$count"
    if (( i % 2 )); then measure "$tmp/reference" base baseline; fi
    measure "$root" current current
    if (( i % 2 == 0 )); then measure "$tmp/reference" base baseline; fi
done
for name in baseline current; do
    "$go_cmd" run ./internal/benchreport "$tmp/$name.txt"
    mv "$tmp/$name.txt" "$dir/$name.txt"
done
