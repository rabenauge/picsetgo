// Package pngimage reads standalone and embedded PNG images with Picsetgo's size limits.
package pngimage

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// DecodeConfig checks storage requirements before the standard PNG decoder allocates pixels.
func DecodeConfig(r io.Reader) (image.Config, error) {
	if r == nil {
		return image.Config{}, errors.New("nil PNG reader")
	}
	cfg, err := png.DecodeConfig(io.LimitReader(r, imagelimit.MaxBytes))
	if err != nil {
		return image.Config{}, err
	}
	pixels, err := imagelimit.PixelCount(cfg.Width, cfg.Height)
	if err != nil {
		return image.Config{}, err
	}
	// A later tRNS chunk can expand grayscale or truecolor to RGBA.
	bytesPerPixel := 4
	switch cfg.ColorModel {
	case color.Gray16Model, color.RGBA64Model, color.NRGBA64Model:
		bytesPerPixel = 8
	default:
		if _, ok := cfg.ColorModel.(color.Palette); ok {
			bytesPerPixel = 1
		}
	}
	if _, err := imagelimit.Bytes(pixels+2*cfg.Width, bytesPerPixel); err != nil {
		return image.Config{}, err
	}
	return cfg, nil
}

func Decode(data []byte) (image.Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	r := bytes.NewReader(data)
	if _, err := DecodeConfig(r); err != nil {
		return nil, err
	}
	r.Reset(data)
	return png.Decode(r)
}
