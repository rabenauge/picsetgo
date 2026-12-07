package farbfeld

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

// DecodeConfig reads the Farbfeld header and preserves its 16-bit color model.
func DecodeConfig(r io.Reader) (image.Config, error) {
	b, err := imagereader.Header(r, 16)
	if err != nil {
		return image.Config{}, err
	}
	if !(Decoder{}).Match(b) {
		return image.Config{}, errors.New("not a farbfeld image")
	}
	w, h := int(binary.BigEndian.Uint32(b[8:12])), int(binary.BigEndian.Uint32(b[12:16]))
	if err := imagelimit.Dimensions(w, h); err != nil {
		return image.Config{}, err
	}
	if _, err := imagelimit.Bytes(w, h, 8); err != nil {
		return image.Config{}, err
	}
	return image.Config{ColorModel: color.NRGBA64Model, Width: w, Height: h}, nil
}
