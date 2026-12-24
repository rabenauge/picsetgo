package iff

import (
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

// Decode reads an IFF bitmap or ANIM image. It buffers the input and
// returns a *picsetgo.Image, including any metadata and animation frames.
// The caller retains ownership of the reader.
func Decode(r io.Reader) (image.Image, error) {
	return imagereader.Decode(r, readerDecoder{})
}

type readerDecoder struct{ Decoder }

func (readerDecoder) Decode(data []byte) (*picsetgo.Image, error) {
	for _, d := range decoders {
		if d.Match(data) {
			img, err := d.Decode(data)
			if err != nil {
				return nil, &picsetgo.DecodeError{Format: d.Format(), Err: err}
			}
			return img, nil
		}
	}
	return Decoder{}.Decode(data)
}
