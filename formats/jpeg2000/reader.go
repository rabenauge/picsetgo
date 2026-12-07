package jpeg2000

import (
	"errors"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// Decode reads one JP2 or J2K image and returns its Picsetgo metadata.
func Decode(r io.Reader) (image.Image, error) {
	if r == nil {
		return nil, errors.New("nil JPEG 2000 reader")
	}
	data, err := imagelimit.ReadInput(r)
	if err != nil {
		return nil, err
	}
	for _, f := range []format{jp2, j2k} {
		if f.Match(data) {
			img, err := f.Decode(data)
			if err != nil {
				return nil, &picsetgo.DecodeError{Format: f.name, Err: err}
			}
			return img, nil
		}
	}
	return nil, errors.New("invalid JPEG 2000 signature")
}
