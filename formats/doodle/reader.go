package doodle

import (
	"image"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagereader"
)

// Decode buffers a bounded reader and preserves the standard picsetgo metadata.
// The caller owns the reader; this function does not close it.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }
