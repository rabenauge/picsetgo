package dib

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagereader"
)

// DecodeConfig reads the DIB header, masks and indexed palette using the same
// validation as Decode. It never reads or allocates decoded raster data.
func DecodeConfig(r io.Reader, opts Options) (image.Config, error) {
	info, err := Inspect(r, opts)
	return info.Config, err
}

// Info includes the header, explicit masks and indexed palette bytes consumed
// by Inspect. PixelOffset is measured from the beginning of the DIB.
type Info struct {
	image.Config
	Raw                []byte
	Depth, PixelOffset int
	Masks              [4]uint32
}

// Inspect reads and validates the same header used for pixel decoding.
func Inspect(r io.Reader, opts Options) (Info, error) {
	b, err := imagereader.Header(r, 4)
	if err != nil {
		return Info{}, err
	}
	size := binary.LittleEndian.Uint32(b)
	switch size {
	case 12, 40, 52, 56, 108, 124:
	default:
		return Info{}, errors.New("unsupported DIB header size")
	}
	rest, err := imagereader.Header(r, int(size)-4)
	if err != nil {
		return Info{}, err
	}
	b = append(b, rest...)
	depth := 0
	colors := uint32(0)
	entrySize := 4
	if size == 12 {
		depth = int(binary.LittleEndian.Uint16(b[10:12]))
		entrySize = 3
	} else {
		depth = int(binary.LittleEndian.Uint16(b[14:16]))
		colors = binary.LittleEndian.Uint32(b[32:36])
	}
	if size == 40 {
		compression := binary.LittleEndian.Uint32(b[16:20])
		masks := 0
		if compression == bitfields {
			masks = 12
		} else if compression == alphaBitfields {
			masks = 16
		}
		extra, err := imagereader.Header(r, masks)
		if err != nil {
			return Info{}, err
		}
		b = append(b, extra...)
	}
	if depth <= 8 {
		if colors == 0 {
			colors = 1 << uint(depth)
		}
		if colors > 1<<uint(depth) {
			return Info{}, errors.New("invalid DIB palette size")
		}
		extra, err := imagereader.Header(r, int(colors)*entrySize)
		if err != nil {
			return Info{}, err
		}
		b = append(b, extra...)
	}
	h, err := parseHeader(b, opts, true)
	if err != nil {
		return Info{}, err
	}
	var model color.Model = color.NRGBAModel
	if h.depth <= 8 {
		model = h.palette
	}
	info := Info{Config: image.Config{ColorModel: model, Width: h.width, Height: h.height}, Raw: b, Depth: h.depth, PixelOffset: h.start}
	for i, c := range h.channels {
		info.Masks[i] = c.mask
	}
	return info, nil
}
