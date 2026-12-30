#!/usr/bin/env bash
# Run from the module root. Only use trusted fixtures with native plugins.
set -euo pipefail

dir=${DECODER_DIR:-build/decoder-compare}
tags=${DECODER_TAGS:-}
corpus=${DECODER_CORPUS:-"$dir/inputs-${tags:-default}"}
runs=${DECODER_RUNS:-7}
passes=${DECODER_PASSES:-3}
if ! [[ "$passes" =~ ^[1-9][0-9]*$ && "$runs" =~ ^[1-9][0-9]{0,2}$ ]] ||
   (( passes % 2 == 0 || runs % 2 == 0 )); then
    echo "Expected positive odd DECODER_PASSES and DECODER_RUNS (up to 999 runs)" >&2
    exit 1
fi

mkdir -p "$dir"
if [[ ${1:-} != --memory && ${1:-} != --peak ]]; then
    pkg-config --print-errors --exists Qt6Gui vips 'MagickWand >= 7'
    "${CXX:-c++}" -std=c++17 -O3 -fPIC -DQT_NO_KEYWORDS scripts/decoder-compare.cpp \
        -o "$dir/worker" $(pkg-config --cflags --libs Qt6Gui vips MagickWand)
fi
"${GO:-go}" build -tags="$tags" -o "$dir/driver" ./internal/decodercompare
if [[ ! -d "$corpus" ]]; then
    if [[ -n "${DECODER_CORPUS:-}" ]]; then
        echo "No corpus directory at $corpus" >&2
        exit 1
    fi
    staging=$(mktemp -d "$dir/collect.XXXXXXXX")
    python3 scripts/decoder-corpus.py "$staging/inputs" -tags="$tags"
    mv "$staging/inputs" "$corpus"
    rmdir "$staging"
fi

runner=()
if [[ -n "${DECODER_CPU:-}" ]]; then
    runner=(taskset -c "$DECODER_CPU")
fi
export GOMAXPROCS=1 OMP_NUM_THREADS=1 OPENBLAS_NUM_THREADS=1
export MAGICK_THREAD_LIMIT=1 VIPS_CONCURRENCY=1
if [[ ${1:-} == --memory || ${1:-} == --peak ]]; then
    mode=${1#--}
    args=(-memory)
    if [[ $mode == peak ]]; then args+=(-peak); fi
    "${runner[@]}" "$dir/driver" "${args[@]}" -runs "$runs" "$corpus" > "$dir/$mode.tsv"
    python3 scripts/decoder_memory.py "$dir/$mode.tsv" > "$dir/$mode.md"
    echo "Wrote $dir/$mode.md and $dir/$mode.tsv"
    exit 0
fi
files=()
for ((i=1; i<=passes; ++i)); do
    echo "Decoder comparison $i/$passes using $corpus"
    file="$dir/pass-$i.tsv"
    log="$dir/pass-$i.log"
    "${runner[@]}" "$dir/driver" -worker "$dir/worker" -runs "$runs" "$corpus" \
        > "$file" 2> "$log" || { tail -20 "$log" >&2; exit 1; }
    head -3 "$log"
    grep '^missing decoder ' "$log" >&2 || true
    files+=("$file")
done
python3 scripts/decoder_report.py "$dir/comparison" "${files[@]}"
echo "Wrote $dir/comparison.md and $dir/comparison.tsv"
