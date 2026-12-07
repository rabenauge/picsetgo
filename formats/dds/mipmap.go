package dds

import (
	"fmt"
	"math/bits"
)

// MipLevelInfo describes one complete level in the DDS payload. Level zero
// is the largest image. Its metadata is shared by the registry and CLI.
type MipLevelInfo struct {
	Level  int `json:"level"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type mipSurface struct {
	MipLevelInfo
	offset, size, stride int
}

func (h textureHeader) maxMipLevels() int {
	if h.legacyMultiSurface {
		// Preserve the leading image of legacy cube/volume files. Their
		// layout is outside the single 2D mipmap selector.
		return 1
	}
	return bits.Len(uint(max(h.width, h.height)))
}

func (h textureHeader) checkMipLevel(level int) error {
	if level < 0 || uint64(level) >= uint64(h.mipCount) || level >= h.maxMipLevels() {
		return fmt.Errorf("DDS mipmap level %d is out of range", level)
	}
	return nil
}

func truncatedMip(level int) error {
	return fmt.Errorf("truncated DDS pixel data for mipmap level %d", level)
}

func (h textureHeader) mipLevels(fileSize int) []mipSurface {
	return h.mipLayout(fileSize, uint64(fileSize) == h.alignedMipSize())
}

func (h textureHeader) mipLayout(fileSize int, alignRows bool) []mipSurface {
	if fileSize < h.offset {
		return nil
	}
	count := int(min(uint64(h.mipCount), uint64(h.maxMipLevels())))
	levels := make([]mipSurface, 0, count)
	w, height := h.width, h.height
	offset := h.offset
	for i := range count {
		var rows, stride int
		if h.blockSize != 0 {
			rows, stride = (height+3)/4, (w+3)/4*h.blockSize
		} else {
			rows, stride = height, w*(h.bitsPerPixel/8)
			if i == 0 {
				stride = max(stride, h.pitch)
			} else if alignRows {
				stride = alignDWORD(stride)
			}
		}
		size := uint64(rows) * uint64(stride)
		if size > uint64(fileSize-offset) {
			break
		}
		levels = append(levels, mipSurface{MipLevelInfo{i, w, height}, offset, int(size), stride})
		offset += int(size)
		w, height = max(1, w/2), max(1, height/2)
	}
	return levels
}

func alignDWORD(n int) int { return (n + 3) &^ 3 }

// alignedMipSize returns the file size that distinguishes a legacy chain with
// padded rows from the usual packed layout. Zero means there is no ambiguity.
func (h textureHeader) alignedMipSize() uint64 {
	count := h.maxMipLevels()
	if uint64(count) < uint64(h.mipCount) {
		return 0
	}
	count = int(h.mipCount)
	if h.blockSize != 0 || h.offset == dx10PixelOffset || count < 2 {
		return 0
	}
	bytesPerPixel := h.bitsPerPixel / 8
	baseRow := h.width * bytesPerPixel
	if h.pitch != alignDWORD(baseRow) {
		return 0
	}
	packed := uint64(h.offset) + uint64(h.pitch)*uint64(h.height)
	aligned := packed
	w, height := h.width, h.height
	for level := 1; level < count; level++ {
		w, height = max(1, w/2), max(1, height/2)
		row := w * bytesPerPixel
		packed += uint64(row) * uint64(height)
		aligned += uint64(alignDWORD(row)) * uint64(height)
	}
	if packed == aligned {
		return 0
	}
	return aligned
}
