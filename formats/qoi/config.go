package qoi

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

// DecodeConfig reads the QOI header without decoding pixel data.
func DecodeConfig(r io.Reader) (image.Config, error) {
	b, err := imagereader.Header(r, 14)
	if err != nil {
		return image.Config{}, err
	}
	if !(Decoder{}).Match(b) {
		return image.Config{}, errors.New("not a QOI image")
	}
	if (b[12] != 3 && b[12] != 4) || b[13] > 1 {
		return image.Config{}, errors.New("unsupported QOI channels or colorspace")
	}
	w, h := int(binary.BigEndian.Uint32(b[4:8])), int(binary.BigEndian.Uint32(b[8:12]))
	if err := imagelimit.Dimensions(w, h); err != nil {
		return image.Config{}, err
	}
	return image.Config{ColorModel: color.NRGBAModel, Width: w, Height: h}, nil
}
