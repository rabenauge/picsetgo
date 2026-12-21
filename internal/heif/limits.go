package heif

import (
	"fmt"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// DecodeOptions optionally tightens the library's default pixel/buffer limits. Zero
// fields retain defaults; larger values never weaken them. Width and height
// bound transformed output; MaxPixels also bounds coded image allocations.
// MaxMemoryBytes bounds libheif-managed memory (not codec-private workspace)
// and requires libheif >= 1.20 when explicitly set.
type DecodeOptions struct {
	MaxWidth, MaxHeight, MaxPixels, MaxMemoryBytes int
}

func (l DecodeOptions) normalized() (DecodeOptions, error) {
	if l.MaxWidth < 0 || l.MaxHeight < 0 || l.MaxPixels < 0 || l.MaxMemoryBytes < 0 {
		return DecodeOptions{}, fmt.Errorf("negative HEIC/AVIF limit")
	}
	clamp := func(n, maximum int) int {
		if n == 0 || n > maximum {
			return maximum
		}
		return n
	}
	return DecodeOptions{
		MaxWidth:       clamp(l.MaxWidth, imagelimit.MaxPixels),
		MaxHeight:      clamp(l.MaxHeight, imagelimit.MaxPixels),
		MaxPixels:      clamp(l.MaxPixels, imagelimit.MaxPixels),
		MaxMemoryBytes: clamp(l.MaxMemoryBytes, imagelimit.MaxBytes),
	}, nil
}

func (l DecodeOptions) dimensions(width, height int) error {
	pixels, err := imagelimit.PixelCount(width, height)
	if err != nil {
		return err
	}
	if width > l.MaxWidth || height > l.MaxHeight || pixels > l.MaxPixels {
		return fmt.Errorf("HEIC/AVIF dimensions %dx%d exceed caller limits: %w", width, height, picsetgo.ErrDecodeLimit)
	}
	return nil
}

// Metadata parsing allocates no full raster. Apply its native memory cap during
// openInput, but require pixel storage only when a raster is about to be decoded.
func (l DecodeOptions) rasterBytes(width, height int) error {
	if err := l.dimensions(width, height); err != nil {
		return err
	}
	pixels, err := imagelimit.PixelCount(width, height)
	if err != nil {
		return err
	}
	count, err := imagelimit.Bytes(pixels, 4)
	if err != nil {
		return err
	}
	if count > l.MaxMemoryBytes {
		return fmt.Errorf("HEIC/AVIF pixels exceed caller memory limit: %w", picsetgo.ErrDecodeLimit)
	}
	return nil
}
