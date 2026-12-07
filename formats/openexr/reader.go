package openexr

import (
	"errors"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// Decode buffers bounded OpenEXR input and returns *picsetgo.Image through the
// standard image.Image interface. The caller retains ownership of the reader.
func Decode(r io.Reader) (image.Image, error) {
	if r == nil {
		return nil, errors.New("nil OpenEXR reader")
	}
	data, err := imagelimit.ReadInput(r)
	if err != nil {
		return nil, err
	}
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		return nil, &picsetgo.DecodeError{Format: "openexr", Err: err}
	}
	return img, nil
}
