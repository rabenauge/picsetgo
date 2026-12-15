package gxtexture

import (
	"encoding/binary"
	"errors"
	"io"
	"math/bits"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const BTIHeaderSize = 32

// MatchBTI checks the full extent because BTI has no signature.
func MatchBTI(data []byte, length int64) bool {
	h, err := ParseBTI(data)
	if err != nil {
		return false
	}
	// Standalone files end with the texture or palette, sometimes padded to
	// a 32-byte GX boundary. BTI has no magic to distinguish embedded headers.
	end := h.End()

	return length == end || length == (end+31)&^31
}

type BTIHeader struct {
	Width, Height, Mipmaps   int
	Format                   PixelFormat
	PaletteFormat            PaletteFormat
	PaletteEntries           int
	PaletteStart, PaletteEnd int64
	DataStart, DataEnd       int64
}

func (h BTIHeader) End() int64 { return max(h.DataEnd, h.PaletteEnd) }

func ParseBTI(data []byte) (BTIHeader, error) {
	var h BTIHeader
	if len(data) < BTIHeaderSize {
		return h, io.ErrUnexpectedEOF
	}
	h.Format = PixelFormat(data[0])
	h.Width = int(binary.BigEndian.Uint16(data[2:4]))
	h.Height = int(binary.BigEndian.Uint16(data[4:6]))
	if err := imagelimit.Dimensions(h.Width, h.Height); err != nil {
		return h, err
	}
	if data[6] > 2 || data[7] > 2 || data[8] > 1 || data[20] > 5 || data[21] > 1 {
		return h, errors.New("invalid BTI sampler or palette flags")
	}
	h.Mipmaps = int(data[24])
	// Some single-level files leave the image count at zero.
	if h.Mipmaps == 0 && data[16] == 0 && data[23] == 0 {
		h.Mipmaps = 1
	}
	if h.Mipmaps < 1 || h.Mipmaps > bits.Len(uint(max(h.Width, h.Height))) {
		return h, errors.New("invalid BTI mipmap count")
	}

	h.DataStart = int64(binary.BigEndian.Uint32(data[28:32]))
	if h.DataStart < BTIHeaderSize {
		return h, errors.New("invalid BTI texture offset")
	}
	h.DataEnd = h.DataStart
	for level := range h.Mipmaps {
		size, err := h.Format.ByteSize(max(1, h.Width>>level), max(1, h.Height>>level))
		if err != nil {
			return h, err
		}
		h.DataEnd += int64(size)
	}

	h.PaletteEntries = int(binary.BigEndian.Uint16(data[10:12]))
	if limit := h.Format.PaletteLimit(); limit > 0 {
		h.PaletteFormat = PaletteFormat(data[9])
		h.PaletteStart = int64(binary.BigEndian.Uint32(data[12:16]))
		h.PaletteEnd = h.PaletteStart + int64(2*h.PaletteEntries)
		if h.PaletteFormat > PaletteRGB5A3 || h.PaletteEntries < 1 || h.PaletteEntries > limit {
			return h, errors.New("invalid BTI palette format or entry count")
		}
		if h.PaletteStart < BTIHeaderSize || (h.PaletteStart < h.DataEnd && h.DataStart < h.PaletteEnd) {
			return h, errors.New("invalid or overlapping BTI palette offset")
		}
	} else if h.PaletteEntries != 0 || data[8] != 0 {
		return h, errors.New("unexpected BTI palette for nonindexed texture")
	}
	if h.End() > imagelimit.MaxBytes {
		return h, errors.New("BTI texture layout exceeds input limit")
	}
	return h, nil
}
