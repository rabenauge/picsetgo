// Package tiffcodec checks TIFF preview dimensions and memory limits before
// pixel decoding.
package tiffcodec

import (
	stdtiff "golang.org/x/image/tiff"
	"image"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

func Config(r io.Reader) (image.Config, error) {
	config, err := stdtiff.DecodeConfig(r)
	if err != nil {
		return image.Config{}, err
	}
	if err := imagelimit.Dimensions(config.Width, config.Height); err != nil {
		return config, err
	}
	// Match x/image/tiff's conservative maximum of eight bytes per pixel,
	// including 16-bit RGBA, before allocating the decoded image.
	if _, err := imagelimit.Bytes(config.Width, config.Height, 8); err != nil {
		return config, err
	}
	return config, nil
}
