package bmp

import (
	"encoding/binary"
	"errors"
	"image"
	"io"

	"github.com/rabenauge/picsetgo/internal/dib"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

// DecodeConfig reads BMP headers and any palette without reading pixels.
func DecodeConfig(r io.Reader) (image.Config, error) {
	b, err := imagereader.Header(r, 14)
	if err != nil {
		return image.Config{}, err
	}
	if !(Decoder{}).Match(b) {
		return image.Config{}, errors.New("not a BMP image")
	}
	offset := uint64(binary.LittleEndian.Uint32(b[10:14]))
	if offset <= 14 || offset > uint64(^uint(0)>>1) {
		return image.Config{}, errors.New("invalid BMP pixel data offset")
	}
	return dib.DecodeConfig(r, dib.Options{PixelOffset: int(offset) - 14})
}
