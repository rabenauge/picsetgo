// Package imagereader adapts Picsetgo's byte decoders to Go's reader interface.
package imagereader

import (
	"errors"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// Decode buffers the input and invokes precisely the supplied decoder.
// It preserves Picsetgo metadata through the returned *picsetgo.Image.
func Decode(r io.Reader, d picsetgo.Decoder) (image.Image, error) {
	data, err := imagelimit.ReadInput(r)
	if err != nil {
		return nil, err
	}
	img, err := d.Decode(data)
	if err != nil {
		var decoded *picsetgo.DecodeError
		if errors.As(err, &decoded) {
			return nil, err
		}
		return nil, &picsetgo.DecodeError{Format: d.Format(), Err: err}
	}
	return img, nil
}

// Header reads exactly size bytes without reading ahead into pixel data.
func Header(r io.Reader, size int) ([]byte, error) {
	if r == nil {
		return nil, errors.New("picsetgo: nil reader")
	}
	b := make([]byte, size)
	_, err := io.ReadFull(r, b)
	if err != nil {
		return nil, err
	}
	return b, nil
}
