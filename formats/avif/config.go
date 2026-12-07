package avif

import (
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"image"
	"io"
)

// DecodeConfig reads primary-image metadata without decoding pixels.
// The input is buffered within picsetgo's encoded-input limit; the reader stays
// owned by the caller. AVIF dimensions are coded, before crop/rotation/mirror.
func DecodeConfig(r io.Reader) (image.Config, error) {
	data, err := imagelimit.ReadInput(r)
	if err != nil {
		return image.Config{}, err
	}
	return (Decoder{}).DecodeConfig(data, nil)
}
