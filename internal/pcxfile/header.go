package pcxfile

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image/color"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const HeaderSize = 128

func Match(data []byte) bool {
	return len(data) >= HeaderSize &&
		data[0] == 0x0a &&
		data[2] == 0x01 &&
		data[65] > 0
}

type Header struct {
	Version                  uint8
	BitsPerPixel             uint8
	XMin                     uint16
	YMin                     uint16
	XMax                     uint16
	YMax                     uint16
	XResolution, YResolution uint16
	Palette16                [16]color.RGBA
	Planes                   uint8
	BytesPerLine             uint16
	PaletteInfo              uint16
}

func Parse(data []byte) (Header, error) {
	var h Header
	if !Match(data) {
		return h, errors.New("not a PCX image")
	}
	h.Version = data[1]
	h.BitsPerPixel = data[3]
	h.XMin = binary.LittleEndian.Uint16(data[4:6])
	h.YMin = binary.LittleEndian.Uint16(data[6:8])
	h.XMax = binary.LittleEndian.Uint16(data[8:10])
	h.YMax = binary.LittleEndian.Uint16(data[10:12])
	h.XResolution = binary.LittleEndian.Uint16(data[12:14])
	h.YResolution = binary.LittleEndian.Uint16(data[14:16])
	for i := 0; i < 16; i++ {
		o := 16 + i*3
		h.Palette16[i] = color.RGBA{R: data[o], G: data[o+1], B: data[o+2], A: 255}
	}
	h.Planes = data[65]
	h.BytesPerLine = binary.LittleEndian.Uint16(data[66:68])
	h.PaletteInfo = binary.LittleEndian.Uint16(data[68:70])
	if h.XMax < h.XMin || h.YMax < h.YMin {
		return h, errors.New("invalid PCX dimensions")
	}
	width, height := h.Width(), h.Height()
	if err := imagelimit.Dimensions(width, height); err != nil {
		return h, err
	}
	if h.BytesPerLine == 0 {
		return h, errors.New("invalid PCX bytes per line")
	}
	switch h.BitsPerPixel {
	case 1, 2, 4, 8:
	default:
		return h, fmt.Errorf("invalid PCX bits per pixel %d", h.BitsPerPixel)
	}
	rowBits, err := imagelimit.Mul(width, int(h.BitsPerPixel))
	if err != nil {
		return h, fmt.Errorf("invalid PCX row size: %w", err)
	}
	roundedRowBits, err := imagelimit.Sum(rowBits, 7)
	if err != nil {
		return h, fmt.Errorf("invalid PCX row size: %w", err)
	}
	minBytesPerLine := roundedRowBits / 8
	if int(h.BytesPerLine) < minBytesPerLine {
		return h, fmt.Errorf("invalid PCX bytes per line %d, need at least %d", h.BytesPerLine, minBytesPerLine)
	}

	return h, nil
}

func (h Header) Width() int  { return int(h.XMax) - int(h.XMin) + 1 }
func (h Header) Height() int { return int(h.YMax) - int(h.YMin) + 1 }
