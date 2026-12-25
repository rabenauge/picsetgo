package pxr

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

type tile struct {
	h          Header
	x, y, step int
	dst        *raster
}

func (t tile) decode(b []byte) error {
	size := t.step * t.h.Channels()
	if t.h.Storage >= 2 {
		if len(b)/size/t.h.TileWidth < t.h.TileHeight {
			return io.ErrUnexpectedEOF
		}
		if t.dst == nil {
			return nil
		}
		for y := range min(t.h.TileHeight, t.h.Height-t.y) {
			row := b[y*t.h.TileWidth*size:]
			for x := range min(t.h.TileWidth, t.h.Width-t.x) {
				t.dst.put((t.y+y)*t.h.Width+t.x+x, row[x*size:], nil)
			}
		}
		return nil
	}
	return t.packets(b, size)
}

// Each packet covers part of one row within one disk block. Its count
// gives the number of literal pixels or runs, and both counts start at one.
func (t tile) packets(b []byte, size int) error {
	block := t.h.BlockSize
	if block == 0 {
		block = len(b)
	}
	pos := 0
	for y := range t.h.TileHeight {
		for x := 0; x < t.h.TileWidth; {
			if pos >= len(b) {
				return io.ErrUnexpectedEOF
			}
			end := min(len(b), pos+block-pos%block)
			if end-pos < 2 || binary.LittleEndian.Uint16(b[pos:]) == 0 {
				pos = end
				continue
			}
			word := int(binary.LittleEndian.Uint16(b[pos:]))
			pos += 2
			op, n := word>>12, (word&4095)+1
			if op < 1 || op > 4 {
				return fmt.Errorf("invalid packet type %d", op)
			}
			pixelBytes := size
			var alpha []byte
			if op >= 3 {
				if !t.h.HasAlpha() {
					return errors.New("shared alpha without alpha channel")
				}
				if end-pos < t.step {
					return io.ErrUnexpectedEOF
				}
				alpha = b[pos : pos+t.step]
				pos += t.step
				pixelBytes -= t.step
			}
			for range n {
				count := 1
				if op == 2 || op == 4 {
					if pos >= end {
						return io.ErrUnexpectedEOF
					}
					count = int(b[pos]) + 1
					pos++
				}
				if count > t.h.TileWidth-x {
					return errors.New("packet crosses scanline")
				}
				if end-pos < pixelBytes {
					return io.ErrUnexpectedEOF
				}
				if t.dst != nil && t.y+y < t.h.Height {
					for j := 0; j < count && t.x+x+j < t.h.Width; j++ {
						t.dst.put((t.y+y)*t.h.Width+t.x+x+j, b[pos:], alpha)
					}
				}
				pos += pixelBytes
				x += count
			}
		}
	}
	return nil
}
