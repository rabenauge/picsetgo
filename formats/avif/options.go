package avif

import (
	"bytes"
	"errors"
	"fmt"
	"image"

	gavif "github.com/gen2brain/gav1d/avif"
	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// DecodeOptions tightens coded primary geometry and decoded raster allowances.
// Zero fields keep picsetgo defaults; larger values cannot weaken them.
// MaxDecodedBytes conservatively allows eight bytes per pixel even for 8-bit
// headers, because grid items and inconsistent headers can decode at 16 bits.
// This bounds each raster/frame, not aggregate parser/codec memory or process RSS.
type DecodeOptions struct {
	MaxWidth, MaxHeight, MaxPixels, MaxDecodedBytes int
}

func (o *DecodeOptions) normalized() (DecodeOptions, error) {
	var n DecodeOptions
	if o != nil {
		n = *o
	}
	if n.MaxWidth < 0 || n.MaxHeight < 0 || n.MaxPixels < 0 || n.MaxDecodedBytes < 0 {
		return DecodeOptions{}, errors.New("negative AVIF decode option")
	}
	clamp := func(value, maximum int) int {
		if value == 0 || value > maximum {
			return maximum
		}
		return value
	}
	n.MaxWidth = clamp(n.MaxWidth, imagelimit.MaxPixels)
	n.MaxHeight = clamp(n.MaxHeight, imagelimit.MaxPixels)
	n.MaxPixels = clamp(n.MaxPixels, imagelimit.MaxPixels)
	n.MaxDecodedBytes = clamp(n.MaxDecodedBytes, imagelimit.MaxBytes)
	return n, nil
}

func (o DecodeOptions) dimensions(w, h int) error {
	n, err := imagelimit.PixelCount(w, h)
	if err != nil {
		return err
	}
	if w > o.MaxWidth || h > o.MaxHeight || n > o.MaxPixels {
		return fmt.Errorf("AVIF dimensions %dx%d exceed caller limit: %w", w, h, picsetgo.ErrDecodeLimit)
	}
	return nil
}

func (o DecodeOptions) rasterBytes(w, h int) error {
	if err := o.dimensions(w, h); err != nil {
		return err
	}
	n, err := imagelimit.Bytes(w, h, 8)
	if err != nil {
		return err
	}
	if n > o.MaxDecodedBytes {
		return fmt.Errorf("AVIF raster exceeds caller decoded byte limit: %w", picsetgo.ErrDecodeLimit)
	}
	return nil
}

// DecodeConfig reads coded primary-image geometry without decoding pixels.
// Unlike Decode, it does not apply crop, rotation or mirror transforms. It
// validates geometry options but does not require the future raster's byte
// allowance. Parser metadata allocations are not bounded by MaxDecodedBytes.
func (d Decoder) DecodeConfig(data []byte, options *DecodeOptions) (image.Config, error) {
	if !d.Match(data) {
		return image.Config{}, errors.New("not an AVIF image")
	}
	limits, err := options.normalized()
	if err != nil {
		return image.Config{}, err
	}
	if _, err := imagelimit.Bytes(len(data)); err != nil {
		return image.Config{}, err
	}
	cfg, err := gavif.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return image.Config{}, err
	}
	if err := limits.dimensions(cfg.Width, cfg.Height); err != nil {
		return image.Config{}, err
	}
	return cfg, nil
}
