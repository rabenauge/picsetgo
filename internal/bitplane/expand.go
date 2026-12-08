// Package bitplane converts packed bitplanes to raster pixels.
package bitplane

import "encoding/binary"

// Each byte lane contains the bit for one pixel, leftmost pixel first.
var expanded = func() [256]uint64 {
	var table [256]uint64
	for value := range table {
		for pixel := range 8 {
			bit := uint64(value>>uint(7-pixel)) & 1
			table[value] |= bit << uint(pixel*8)
		}
	}
	return table
}()

// Expand puts the eight bits of a plane byte into separate byte lanes.
// The leftmost pixel (the high bit) occupies the low byte.
func Expand(b byte) uint64 { return expanded[b] }

// PutMonoByte writes eight palette indices in MSB-first order.
func PutMonoByte(dst []byte, bits, zero, one byte) {
	background := uint64(zero) * 0x0101010101010101
	binary.LittleEndian.PutUint64(dst, background^Expand(bits)*uint64(zero^one))
}

// DecodeMonoRow expands an MSB-first raster row. The length of dst excludes
// padding bits and zero and one are the output bytes for each bit value.
func DecodeMonoRow(dst, src []byte, zero, one byte) {
	background := uint64(zero) * 0x0101010101010101
	mask := uint64(zero ^ one)
	for len(dst) >= 8 {
		binary.LittleEndian.PutUint64(dst, background^(Expand(src[0])*mask))
		dst = dst[8:]
		src = src[1:]
	}
	if len(dst) > 0 {
		var tail [8]byte
		binary.LittleEndian.PutUint64(tail[:], background^(Expand(src[0])*mask))
		copy(dst, tail[:])
	}
}
