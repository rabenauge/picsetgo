// Package c64hires renders the bitmap and screen memory shared by C64 HiRes image formats.
package c64hires

import (
	"encoding/binary"

	"github.com/rabenauge/picsetgo/internal/bitplane"
)

// Decode fills a 320x200 index raster from 8000 bitmap bytes and 1000 screen bytes.
func Decode(dst, bitmap, screen []byte) {
	const repeatByte = 0x0101010101010101
	for cell, colors := range screen {
		foreground := uint64(colors>>4) * repeatByte
		background := uint64(colors&15) * repeatByte
		start := (cell/40)*8*320 + (cell%40)*8
		for row, bits := range bitmap[cell*8:][:8] {
			mask := bitplane.Expand(bits) * 0xff
			binary.LittleEndian.PutUint64(dst[start+row*320:], foreground&mask|background&^mask)
		}
	}
}
