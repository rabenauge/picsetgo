package gif

import (
	"encoding/binary"
	"fmt"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const (
	maxGIFFrames      = 4096
	maxGIFFramePixels = imagelimit.MaxPixels
)

// checkAnimationLimits walks the block framing before either decoder allocates
// pixel buffers. Structural errors are left to the decoders so the first-frame
// fallback can still accept excess image data and an incomplete tail.
func checkAnimationLimits(data []byte, maxFrames, maxFramePixels int) error {
	if len(data) < 13 {
		return nil
	}
	width, height := gifUint16(data[6:]), gifUint16(data[8:])
	if err := imagelimit.Dimensions(width, height); err != nil {
		return fmt.Errorf("gif: logical screen: %w", err)
	}
	blocks := skipGIFColorTable(data[13:], data[10])
	frames, pixels := 0, 0
	for len(blocks) > 0 {
		kind := blocks[0]
		blocks = blocks[1:]
		switch kind {
		case 0x21: // Extension.
			blocks = skipGIFExtension(blocks)
		case 0x2c: // Image descriptor.
			if len(blocks) < 9 {
				return nil
			}
			left, top := gifUint16(blocks), gifUint16(blocks[2:])
			w, h := gifUint16(blocks[4:]), gifUint16(blocks[6:])
			if left+w > width || top+h > height {
				return nil
			}
			frames++
			if frames > maxFrames {
				return fmt.Errorf("gif: frame count exceeds limit %d", maxFrames)
			}
			if w*h > maxFramePixels-pixels {
				return fmt.Errorf("gif: total frame pixels exceed limit %d: %w", maxFramePixels, picsetgo.ErrDecodeLimit)
			}
			pixels += w * h
			blocks = skipGIFColorTable(blocks[9:], blocks[8])
			if len(blocks) == 0 || blocks[0] < 2 || blocks[0] > 8 {
				return nil
			}
			blocks = skipGIFSubBlocks(blocks[1:])
		default: // Trailer or an unknown block.
			return nil
		}
	}
	return nil
}

func gifUint16(data []byte) int { return int(binary.LittleEndian.Uint16(data)) }

func skipGIFColorTable(data []byte, flags byte) []byte {
	if flags&0x80 == 0 {
		return data
	}
	size := 3 << (1 + (flags & 7))
	if len(data) < size {
		return nil
	}
	return data[size:]
}

func skipGIFExtension(data []byte) []byte {
	if len(data) == 0 {
		return nil
	}
	label := data[0]
	data = data[1:]
	size := 0
	switch label {
	case 0xf9: // Graphic control has a fixed-size block and terminator.
		if len(data) < 6 || data[0] != 4 || data[5] != 0 {
			return nil
		}
		return data[6:]
	case 0x01: // Plain text has a size byte and 12 fixed fields.
		size = 13
	case 0xff: // Application headers may have nonstandard sizes.
		if len(data) == 0 {
			return nil
		}
		size = 1 + int(data[0])
	case 0xfe: // Comment consists entirely of sub-blocks.
	default:
		return nil
	}
	if len(data) < size {
		return nil
	}
	return skipGIFSubBlocks(data[size:])
}

func skipGIFSubBlocks(data []byte) []byte {
	for len(data) > 0 {
		size := int(data[0])
		data = data[1:]
		if size == 0 {
			return data
		}
		if len(data) < size {
			break
		}
		data = data[size:]
	}
	return nil
}
