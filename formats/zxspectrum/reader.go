package zxspectrum

import (
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"image"
	"io"
)

// Decode reads a zxspectrum image. It buffers the input and returns a
// *picsetgo.Image through the standard image.Image interface, preserving
// metadata, warnings and any animation frames. The caller owns the reader.
func Decode(r io.Reader) (image.Image, error) {
	return imagereader.Decode(r, Decoder{})
}
