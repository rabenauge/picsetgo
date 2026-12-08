package farbfeld

import (
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// Decode reads a Farbfeld raster into an owned 16-bit image.
func Decode(r io.Reader) (image.Image, error) {
	data, err := imagelimit.ReadInput(r)
	if err != nil {
		return nil, err
	}
	d := Decoder{}
	img, err := d.decode(data, true)
	if err != nil {
		return nil, &picsetgo.DecodeError{Format: d.Format(), Err: err}
	}
	return img, nil
}
