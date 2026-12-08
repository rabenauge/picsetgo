package xwd

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"slices"

	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

func (h header) decodeRaster(table, raster []byte) (image.Image, error) {
	bounds := image.Rect(0, 0, h.width, h.height)
	var img image.Image
	var setPixel func(int, int, color.RGBA64)
	if h.wide {
		wide := image.NewRGBA64(bounds)
		img, setPixel = wide, wide.SetRGBA64
	} else {
		narrow := image.NewRGBA(bounds)
		img = narrow
		if offsets, ok := h.rgbByteOffsets(); ok {
			for y := range h.height {
				src := raster[y*h.stride : (y+1)*h.stride]
				dst := narrow.Pix[y*narrow.Stride : (y+1)*narrow.Stride]
				rasterconvert.OpaqueRGBRow(dst, src, h.bitsPerPixel/8, offsets[0], offsets[1], offsets[2])
			}
			return narrow, nil
		}
		setPixel = func(x, y int, c color.RGBA64) {
			narrow.SetRGBA(x, y, color.RGBA{R: sample8(c.R), G: sample8(c.G), B: sample8(c.B), A: 255})
		}
	}
	pixelColor := h.colorDecoder(table)
	for y := range h.height {
		rows := raster[y*h.stride:]
		for x := range h.width {
			pixel := h.pixel(rows, x) & h.depthMask
			rgba, ok := pixelColor(pixel)
			if !ok {
				return nil, fmt.Errorf("xwd: pixel (%d, %d) uses missing color index %d", x, y, pixel)
			}
			setPixel(x, y, rgba)
		}
	}
	return img, nil
}

// A narrow TrueColor or DirectColor raster without a color table can use
// its color bytes directly when each mask covers one complete byte.
func (h *header) rgbByteOffsets() (offsets [3]int, ok bool) {
	if h.visual < trueColor || (h.bitsPerPixel != 24 && h.bitsPerPixel != 32) {
		return offsets, false
	}
	for i, ch := range h.channels {
		if ch.maximum != 255 || ch.shift%8 != 0 {
			return offsets, false
		}
		offset := ch.shift / 8
		if h.msbBytes {
			offset = h.bitsPerPixel/8 - 1 - offset
		}
		offsets[i] = offset
	}
	return offsets, true
}

func (h *header) pixel(rows []byte, x int) uint32 {
	if h.bitsPerPixel == 1 {
		pos := uint64(x) + uint64(h.xOffset)
		byteIndex, bit := int(pos/8), uint(pos%8)
		if h.msbBytes != h.msbBits {
			// The bitmap unit is 1, 2 or 4 bytes. Reverse within that unit.
			byteIndex ^= int(h.bitmapUnit/8 - 1)
		}
		if h.msbBits {
			bit = 7 - bit
		}
		pixel := uint32(rows[byteIndex]>>bit) & 1
		if h.format == xyPixmap {
			planeSize := h.height * h.stride
			for plane := 1; plane < h.depth; plane++ {
				pixel = (pixel << 1) | (uint32(rows[plane*planeSize+byteIndex]>>bit) & 1)
			}
		}
		return pixel
	}
	switch h.bitsPerPixel {
	case 4:
		shift := uint(x%2) * 4
		if h.msbBytes {
			shift = 4 - shift
		}
		return uint32(rows[x/2]>>shift) & 0xf
	case 8:
		return uint32(rows[x])
	}
	var order binary.ByteOrder = binary.LittleEndian
	if h.msbBytes {
		order = binary.BigEndian
	}
	pixel := rows[x*(h.bitsPerPixel/8):]
	switch h.bitsPerPixel {
	case 16:
		return uint32(order.Uint16(pixel))
	case 24:
		if h.msbBytes {
			return uint32(order.Uint16(pixel))<<8 | uint32(pixel[2])
		}
		return uint32(order.Uint16(pixel)) | uint32(pixel[2])<<16
	default:
		return order.Uint32(pixel)
	}
}

type channel struct {
	mask    uint32
	shift   int
	maximum uint32
	ramp    map[uint32]uint16
}

func (ch channel) sample(pixel uint32) uint16 {
	index := pixel & ch.mask
	if value, ok := ch.ramp[index]; ok {
		return value
	}
	return scaleSample(index>>ch.shift, ch.maximum)
}

func scaleSample(sample, maximum uint32) uint16 {
	return uint16((uint64(sample)*65535 + uint64(maximum)/2) / uint64(maximum))
}

func sample8(sample uint16) uint8 { return uint8((uint32(sample) + 128) / 257) }

func (h header) colorDecoder(table []byte) func(uint32) (color.RGBA64, bool) {
	if h.visual >= trueColor {
		channels := h.channels
		if len(table) > 0 {
			for i := range channels {
				channels[i].ramp = make(map[uint32]uint16, len(table)/colorEntrySize)
			}
			for entry := range slices.Chunk(table, colorEntrySize) {
				pixel := h.fileOrder.Uint32(entry)
				flags := entry[10] & 7
				for i, ch := range channels {
					if flags == 0 || flags&(1<<i) != 0 {
						ch.ramp[pixel&ch.mask] = h.fileOrder.Uint16(entry[4+i*2:])
					}
				}
			}
		}
		return func(pixel uint32) (color.RGBA64, bool) {
			return color.RGBA64{R: channels[0].sample(pixel), G: channels[1].sample(pixel), B: channels[2].sample(pixel), A: 65535}, true
		}
	}
	if len(table) > 0 {
		palette := make(map[uint32]color.RGBA64, len(table)/colorEntrySize)
		for entry := range slices.Chunk(table, colorEntrySize) {
			palette[h.fileOrder.Uint32(entry)] = color.RGBA64{
				R: h.fileOrder.Uint16(entry[4:]), G: h.fileOrder.Uint16(entry[6:]),
				B: h.fileOrder.Uint16(entry[8:]), A: 65535,
			}
		}
		return func(pixel uint32) (color.RGBA64, bool) {
			c, ok := palette[pixel]
			return c, ok
		}
	}
	return func(pixel uint32) (color.RGBA64, bool) {
		if h.depth == 1 {
			// Without a colormap, a set bitmap bit is the black foreground.
			pixel ^= 1
		}
		gray := scaleSample(pixel, h.depthMask)
		return color.RGBA64{R: gray, G: gray, B: gray, A: 65535}, true
	}
}
