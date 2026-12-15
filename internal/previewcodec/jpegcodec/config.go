// Package jpegcodec checks JPEG preview dimensions and memory limits before
// pixel decoding.
package jpegcodec

import (
	"errors"
	"image"
	stdjpeg "image/jpeg"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

func JPEGConfig(r io.Reader) (image.Config, error) {
	if r == nil {
		return image.Config{}, errors.New("nil JPEG reader")
	}
	cfg, err := stdjpeg.DecodeConfig(io.LimitReader(r, imagelimit.MaxBytes))
	if err != nil {
		return image.Config{}, err
	}
	if err := imagelimit.Dimensions(cfg.Width, cfg.Height); err != nil {
		return cfg, err
	}
	// The decoder pads component planes to MCU boundaries. A progressive
	// scan can store 64 int32 coefficients per 8x8 block of a component.
	if _, err := imagelimit.Bytes((cfg.Width+31)&^31, (cfg.Height+31)&^31, 4); err != nil {
		return cfg, err
	}
	return cfg, nil
}
