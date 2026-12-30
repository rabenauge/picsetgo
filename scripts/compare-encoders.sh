#!/usr/bin/env bash
# Run from the module root with trusted PNG fixtures.
set -euo pipefail
dir=build/benchmarks
mkdir -p "$dir"
pkg-config --print-errors --exists Qt6Gui vips 'MagickWand >= 7'
"${CXX:-c++}" -std=c++17 -O3 -fPIC -DQT_NO_KEYWORDS scripts/encoder-compare.cpp \
    -o "$dir/encoder-worker" $(pkg-config --cflags --libs Qt6Gui vips MagickWand)
"${GO:-go}" build -o "$dir/encoder-driver" ./internal/encodercompare
export GOMAXPROCS=1 OMP_NUM_THREADS=1 OPENBLAS_NUM_THREADS=1
export MAGICK_THREAD_LIMIT=1 VIPS_CONCURRENCY=1
"$dir/encoder-driver" -worker "$dir/encoder-worker" -runs "${ENCODER_RUNS:-3}" "$1" \
    > "$dir/encoder-comparison.md.tmp"
mv "$dir/encoder-comparison.md.tmp" "$dir/encoder-comparison.md"
cat "$dir/encoder-comparison.md"
