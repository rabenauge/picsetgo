//go:build js && wasm

package main

import (
	"bytes"
	"context"
	"syscall/js"

	"github.com/rabenauge/picsetgo/cmd/internal/nativemeta"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/texture"
)

func nativeMetadata(_ js.Value, args []js.Value) any {
	if len(args) != 1 && (len(args) != 2 || args[1].Type() != js.TypeString) {
		return failure("expected bytes and an optional native JSON patch")
	}
	data, err := inputBytes(args[0], maxInputBytes)
	if err != nil {
		return failure(err.Error())
	}
	ctx := context.Background()
	input := bytes.NewReader(data)
	key, err := all.Detect(ctx, input, int64(len(data)))
	if err != nil {
		return failure(err.Error())
	}
	r, err := registry()
	if err != nil {
		return failure(err.Error())
	}
	if _, err := r.Capabilities(key); err != nil {
		return failure(err.Error())
	}
	if len(args) == 1 {
		if key != "pvr" {
			return failure("expected a PowerVR v3 texture")
		}
		blocks, err := texture.ReadPVRBlocks(ctx, input)
		if err != nil {
			return failure(err.Error())
		}
		return map[string]any{"blocks": jsJSON(blocks)}
	}
	var out boundedOutput
	if err := nativemeta.Rewrite(ctx, key, input, &out, []byte(args[1].String())); err != nil {
		return failure(err.Error())
	}
	return metadataOutput(out.Bytes(), key)
}
