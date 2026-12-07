#!/bin/sh
set -eu

# Keep the bytecode and Go's JS runtime on the same toolchain version.
cd "$(dirname "$0")/../.."
bundle=${1:-docs/wasm-example}
go_cmd=${GO:-go}
if [ "$#" -eq 0 ]; then
    # The shipped bundle always includes all format packages.
    export FORMATS=
fi
mkdir -p "$bundle"
GOOS=js GOARCH=wasm CGO_ENABLED=0 GO="$go_cmd" ./scripts/build-formats.sh build -trimpath -buildvcs=false \
    -ldflags='-s -w' -o "$bundle/picsetgo.wasm" ./cmd/picsetgo-wasm
cp -f "$("$go_cmd" env GOROOT)/lib/wasm/wasm_exec.js" "$bundle/wasm_exec.js"

if [ "$#" -eq 0 ]; then
    cp "$bundle/picsetgo.wasm" picsetgo.wasm
    # A previous example build also shipped at this path.
    cp "$bundle/picsetgo.wasm" "$bundle/docs/wasm-example/picsetgo.wasm"
fi
