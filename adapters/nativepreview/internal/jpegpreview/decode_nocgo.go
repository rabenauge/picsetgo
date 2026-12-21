//go:build !cgo

package jpegpreview

import (
	"context"
	"errors"
	"image"
)

const Available = false

func Decode(ctx context.Context, _ []byte, _ int) (*image.NRGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, errors.New("large JPEG previews require CGo and libjpeg")
}

func DecodeLimited(ctx context.Context, data []byte, target, budget int) (*image.NRGBA, error) {
	return Decode(ctx, data, target)
}
