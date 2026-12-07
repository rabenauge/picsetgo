package gim

import (
	"encoding/binary"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo/internal/texturebc"
)

func (s surface) offset(x, y int) int {
	column := x * s.depth / 8
	if s.order == 1 {
		// PSP swizzling traverses each 16-byte by 8-row tile first.
		return (y/8)*s.pitch*8 + (column/16)*128 + (y%8)*16 + column%16
	}
	return y*s.pitch + column
}

func (s surface) index(b []byte, x int) uint32 {
	switch s.format {
	case 4:
		return uint32((b[0] >> uint(4*(x%2))) & 15)
	case 5:
		return uint32(b[0])
	case 6:
		return uint32(binary.LittleEndian.Uint16(b))
	default:
		return binary.LittleEndian.Uint32(b)
	}
}

func five(n uint16) byte { v := byte(n & 31); return v<<3 | v>>2 }
func six(n uint16) byte  { v := byte(n & 63); return v<<2 | v>>4 }

func (s surface) color(b []byte) color.NRGBA {
	if s.format == 3 {
		return color.NRGBA{R: b[0], G: b[1], B: b[2], A: b[3]}
	}
	v := binary.LittleEndian.Uint16(b)
	switch s.format {
	case 0:
		return color.NRGBA{R: five(v), G: six(v >> 5), B: five(v >> 11), A: 255}
	case 1:
		return color.NRGBA{R: five(v), G: five(v >> 5), B: five(v >> 10), A: byte(v>>15) * 255}
	default:
		return color.NRGBA{R: byte(v&15) * 17, G: byte((v>>4)&15) * 17, B: byte((v>>8)&15) * 17, A: byte(v>>12) * 17}
	}
}

// PSP blocks store the color selectors before the endpoints, followed by
// alpha data. Big-endian GIMs use standard BC order for DXT1/3/5 and
// preserve the PSP order for DXT1EXT/3EXT/5EXT.
func (s surface) decodeDXT(img *image.NRGBA, data []byte, bo binary.ByteOrder) {
	kernel := texturebc.RGBADecoder(formatNames[s.format])
	size := s.depth * 2
	for y := 0; y < s.height; y += 4 {
		for x := 0; x < s.width; x += 4 {
			start := (y/4)*s.pitch + (x/4)*size
			block := data[start : start+size]
			var reordered [16]byte
			if bo == binary.LittleEndian || s.extended {
				colors := reordered[size-8 : size]
				copy(colors, block[4:8])
				copy(colors[4:], block[:4])
				switch s.format {
				case 9:
					copy(reordered[:8], block[8:])
				case 10:
					copy(reordered[:2], block[14:])
					copy(reordered[2:8], block[8:14])
				}
				block = reordered[:size]
			}
			var texels [16][4]byte
			kernel(block, &texels)
			for by := 0; by < min(4, s.height-y); by++ {
				row := img.Pix[(y+by)*img.Stride+x*4:]
				for bx := 0; bx < min(4, s.width-x); bx++ {
					copy(row[bx*4:], texels[by*4+bx][:])
				}
			}
		}
	}
}
