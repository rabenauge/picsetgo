package xwd

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image/color"
	"math/bits"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const (
	fixedHeaderSize = 100
	colorEntrySize  = 12
	fileVersion     = 7
	// X11 setup describes the size of a visual's colormap with a 16-bit count.
	maxColors = 1 << 16
)

const (
	xyBitmap = iota
	xyPixmap
	zPixmap
)

const (
	grayScale   = 1
	trueColor   = 4
	directColor = 5
)

type header struct {
	fileOrder                          binary.ByteOrder
	headerSize, rasterStart, rasterEnd int
	format, visual                     uint32
	width, height, stride              int
	bitsPerPixel, depth                int
	depthMask                          uint32
	xOffset, bitmapUnit                uint32
	msbBytes, msbBits                  bool
	channels                           [3]channel
	wide                               bool
}

func parseHeader(data []byte) (header, error) {
	if len(data) < fixedHeaderSize {
		return header{}, errors.New("xwd: truncated fixed header")
	}
	// X11 defines a big-endian header. Some writers stored it and the
	// colormap in native byte order instead.
	var order binary.ByteOrder
	switch {
	case binary.BigEndian.Uint32(data[4:]) == fileVersion:
		order = binary.BigEndian
	case binary.LittleEndian.Uint32(data[4:]) == fileVersion:
		order = binary.LittleEndian
	default:
		return header{}, errors.New("xwd: expected X11 file version 7")
	}
	var field [25]uint32
	for i := range field {
		field[i] = order.Uint32(data[4*i:])
	}
	if field[0] < fixedHeaderSize || field[0] > imagelimit.MaxBytes {
		return header{}, errors.New("xwd: invalid header size")
	}
	if field[4] > imagelimit.MaxPixels || field[5] > imagelimit.MaxPixels {
		return header{}, errors.New("xwd: dimensions exceed pixel limit")
	}
	if field[12] > imagelimit.MaxBytes || field[19] > maxColors {
		return header{}, errors.New("xwd: scanline or color table exceeds size limit")
	}
	if field[2] > zPixmap || field[3] < 1 || field[3] > 32 || field[13] > directColor {
		return header{}, errors.New("xwd: invalid pixmap format, depth or visual class")
	}
	if field[7] > 1 || field[9] > 1 || !validBitmapWidth(field[8]) || !validBitmapWidth(field[10]) {
		return header{}, errors.New("xwd: invalid byte order, bit order, bitmap unit or padding")
	}
	h := header{
		fileOrder: order, headerSize: int(field[0]), format: field[2], visual: field[13],
		width: int(field[4]), height: int(field[5]), stride: int(field[12]),
		bitsPerPixel: int(field[11]), depth: int(field[3]), depthMask: (uint32(1) << field[3]) - 1,
		xOffset: field[6], bitmapUnit: field[8], msbBytes: field[7] == 1, msbBits: field[9] == 1,
		wide: field[19] > 0,
	}
	if err := imagelimit.Dimensions(h.width, h.height); err != nil {
		return header{}, fmt.Errorf("xwd: %w", err)
	}
	if h.format == xyBitmap && h.depth != 1 {
		return header{}, errors.New("xwd: XYBitmap must have depth 1")
	}
	if h.format == zPixmap {
		switch h.bitsPerPixel {
		case 1, 4, 8, 16, 24, 32:
		default:
			return header{}, fmt.Errorf("xwd: unsupported ZPixmap bits per pixel %d", field[11])
		}
		if h.depth > h.bitsPerPixel {
			return header{}, errors.New("xwd: depth exceeds bits per pixel")
		}
	} else if h.bitsPerPixel != 1 {
		return header{}, errors.New("xwd: XY pixels must use one bit per plane")
	}
	if uint64(h.stride) < h.minimumStride() {
		return header{}, errors.New("xwd: scanline cannot hold the declared pixels")
	}

	if h.visual >= trueColor {
		var used uint32
		for i, mask := range field[14:17] {
			if mask == 0 || mask&used != 0 || mask&^h.depthMask != 0 {
				return header{}, errors.New("xwd: missing, overlapping or out-of-range color mask")
			}
			shift := bits.TrailingZeros32(mask)
			maximum := mask >> shift
			if maximum&(maximum+1) != 0 {
				return header{}, errors.New("xwd: noncontiguous color mask")
			}
			h.channels[i] = channel{mask: mask, shift: shift, maximum: maximum}
			h.wide = h.wide || maximum > 255
			used |= mask
		}
	} else if field[19] == 0 {
		if h.depth > 1 && h.visual > grayScale {
			return header{}, errors.New("xwd: indexed pixmap has no color table")
		}
		h.wide = h.depth > 8
	}
	return h.withOffsets(int(field[19]))
}

func validBitmapWidth(width uint32) bool { return width == 8 || width == 16 || width == 32 }

func (h header) minimumStride() uint64 {
	if h.bitsPerPixel != 1 {
		return (uint64(h.width)*uint64(h.bitsPerPixel) + 7) / 8
	}
	bitCount := uint64(h.width) + uint64(h.xOffset)
	if h.msbBytes != h.msbBits {
		unit := uint64(h.bitmapUnit)
		// Reversing bytes within a bitmap unit can address its last byte.
		return ((bitCount + unit - 1) / unit) * (unit / 8)
	}
	return (bitCount + 7) / 8
}

func (h header) withOffsets(colorCount int) (header, error) {
	planes := 1
	if h.format == xyPixmap {
		planes = h.depth
	}
	rasterBytes, err := imagelimit.Bytes(h.stride, h.height, planes)
	if err != nil {
		return header{}, fmt.Errorf("xwd: invalid raster size: %w", err)
	}
	h.rasterStart = h.headerSize + colorCount*colorEntrySize
	h.rasterEnd, err = imagelimit.Add(h.rasterStart, rasterBytes)
	if err != nil {
		return header{}, fmt.Errorf("xwd: invalid file size: %w", err)
	}
	pixelBytes := 4
	if h.wide {
		pixelBytes = 8
	}
	if _, err := imagelimit.Bytes(h.width, h.height, pixelBytes); err != nil {
		return header{}, fmt.Errorf("xwd: invalid decoded size: %w", err)
	}
	return h, nil
}

func (h header) colorModel() color.Model {
	if h.wide {
		return color.RGBA64Model
	}
	return color.RGBAModel
}
