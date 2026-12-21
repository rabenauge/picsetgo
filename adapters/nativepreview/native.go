// Package nativepreview provides the optional CGo JPEG and PNG reducer for
// picsetgo.PreviewOptions. Importing PicSetGo alone requires no native codecs.
package nativepreview

import (
	"context"
	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/adapters/nativepreview/internal/jpegpreview"
	"github.com/rabenauge/picsetgo/adapters/nativepreview/internal/pngpreview"
	"image"
)

const Available = jpegpreview.Available && pngpreview.Available

// Reduce decodes one raster with a maximum edge of 1024 pixels.
func Reduce(ctx context.Context, format string, data []byte, edge, budget int) (*image.NRGBA, error) {
	if !Available || budget <= 0 || len(data) > 64<<20 {
		return nil, picsetgo.ErrDecodeLimit
	}
	switch format {
	case "jpeg":
		return jpegpreview.DecodeLimited(ctx, data, edge, budget)
	case "png":
		return pngpreview.DecodeLimited(ctx, data, edge, budget)
	default:
		return nil, image.ErrFormat
	}
}
