//go:build !libheif || !cgo

package heif

import (
	"errors"
	"image"

	"github.com/rabenauge/picsetgo"
)

// Enabled reports whether the native HEIC decoder was built in.
const Enabled = false

// NativeMemoryLimit is unavailable without the native decoder.
const NativeMemoryLimit = false

// Decode reports how to enable the optional native decoder.
func Decode(data []byte, format string) (*picsetgo.Image, error) {
	return nil, errors.New("HEIC decoding requires libheif: install libheif development files and HEVC decoder plugins, then build with CGO_ENABLED=1 and -tags libheif")
}

// DecodeConfig reports the optional backend setup without decoding pixels.
func DecodeConfig(data []byte, format string, limits DecodeOptions) (image.Config, error) {
	_, err := Decode(data, format)
	return image.Config{}, err
}

// DecodeWithLimits reports the optional backend setup.
func DecodeWithLimits(data []byte, format string, limits DecodeOptions) (*picsetgo.Image, error) {
	return Decode(data, format)
}
