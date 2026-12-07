package tim

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

// DecodeConfig reads TIM framing, skipping any embedded CLUT, without reading
// or allocating the image raster.
func DecodeConfig(r io.Reader) (image.Config, error) {
	b, err := imagereader.Header(r, 8)
	if err != nil {
		return image.Config{}, err
	}
	if !(Decoder{}).Match(b) {
		return image.Config{}, errors.New("not a standard TIM image")
	}
	flags := binary.LittleEndian.Uint32(b[4:8])
	mode := flags & 7
	if mode > 3 || (mode < 2 && flags&8 == 0) {
		return image.Config{}, errors.New("unsupported TIM pixel mode or missing CLUT")
	}
	if flags&8 != 0 {
		w, _, size, err := configBlock(r)
		if err != nil {
			return image.Config{}, fmt.Errorf("TIM CLUT: %w", err)
		}
		if mode < 2 {
			paletteSize := 16
			if mode == 1 {
				paletteSize = 256
			}
			if w%paletteSize != 0 {
				return image.Config{}, errors.New("TIM CLUT must contain complete palettes")
			}
		}
		if _, err := io.CopyN(io.Discard, r, int64(size-12)); err != nil {
			return image.Config{}, err
		}
	}
	w, h, _, err := configBlock(r)
	if err != nil {
		return image.Config{}, fmt.Errorf("TIM pixels: %w", err)
	}
	switch mode {
	case 0:
		w *= 4
	case 1:
		w *= 2
	case 3:
		w = w * 2 / 3
	}
	if err := imagelimit.Dimensions(w, h); err != nil {
		return image.Config{}, err
	}
	if _, err := imagelimit.Bytes(w, h, 4); err != nil {
		return image.Config{}, err
	}
	return image.Config{ColorModel: color.NRGBAModel, Width: w, Height: h}, nil
}

func configBlock(r io.Reader) (int, int, int, error) {
	b, err := imagereader.Header(r, 12)
	if err != nil {
		return 0, 0, 0, err
	}
	size := uint64(binary.LittleEndian.Uint32(b[:4]))
	w, h := int(binary.LittleEndian.Uint16(b[8:10])), int(binary.LittleEndian.Uint16(b[10:12]))
	if err := imagelimit.Dimensions(w, h); err != nil {
		return 0, 0, 0, err
	}
	n, err := imagelimit.Bytes(w, h, 2)
	if err != nil {
		return 0, 0, 0, err
	}
	expected := uint64(n) + 12
	if size != expected && !(expected%4 == 2 && size == expected+2) {
		return 0, 0, 0, errors.New("invalid TIM block size")
	}
	return w, h, int(size), nil
}
