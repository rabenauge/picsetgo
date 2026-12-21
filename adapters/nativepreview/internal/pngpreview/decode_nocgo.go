//go:build !cgo

package pngpreview

import (
	"context"
	"errors"
	"image"
)

const Available = false

// Decode needs libpng's native row decoder; ordinary small images continue to
// use Go's image decoders when CGo is disabled.
func Decode(ctx context.Context, _ []byte, _ int) (*image.NRGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, errors.New("large PNG previews require CGo and libpng")
}

func DecodeLimited(ctx context.Context, data []byte, target, budget int) (*image.NRGBA, error) {
	return Decode(ctx, data, target)
}
