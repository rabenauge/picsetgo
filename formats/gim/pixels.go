package gim

import (
	"encoding/binary"
	"errors"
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

func (s surface) index(row []byte, x int) uint32 {
	switch s.format {
	case 4:
		return uint32((row[x/2] >> uint(4*(x%2))) & 15)
	case 5:
		return uint32(row[x])
	case 6:
		return uint32(binary.LittleEndian.Uint16(row[2*x:]))
	default:
		return binary.LittleEndian.Uint32(row[4*x:])
	}
}

func (s surface) paletteColor(data []byte, index int) color.NRGBA {
	x, y := index%s.width, index/s.width
	return s.color(data[s.offset(x, y):])
}

func (p picture) decodePixels(img *image.NRGBA, data []byte) error {
	s := p.image
	entries := p.palette.width * p.palette.height
	pal := data[p.palette.base:]
	var cache [256]color.NRGBA
	cached := 0
	if s.indexed() {
		// Expand the small PSP palettes once. Wide indices can still address
		// any entry in a larger palette without staging another full image.
		cached = min(entries, len(cache))
		if s.format == 4 {
			cached = min(cached, 16)
		}
		for i := range cached {
			cache[i] = p.palette.paletteColor(pal, i)
		}
	}

	span := s.width
	if s.order == 1 {
		span = 16 * 8 / s.depth // one contiguous row of a PSP tile
	}
	for y := range s.height {
		for x := 0; x < s.width; x += span {
			n := min(span, s.width-x)
			src := data[s.base+s.offset(x, y):]
			dst := img.Pix[y*img.Stride+4*x:][:4*n]
			switch {
			case s.format == 3:
				copy(dst, src)
			case s.indexed():
				for i := range n {
					index := s.index(src, i)
					var c color.NRGBA
					if index < uint32(cached) {
						c = cache[index]
					} else {
						if index >= uint32(entries) {
							return errors.New("GIM index exceeds palette dimensions")
						}
						c = p.palette.paletteColor(pal, int(index))
					}
					putPixel(dst[4*i:], c)
				}
			default:
				for i := range n {
					putPixel(dst[4*i:], s.color(src[2*i:]))
				}
			}
		}
	}
	return nil
}

func putPixel(dst []byte, c color.NRGBA) {
	pixel := dst[:4]
	pixel[0], pixel[1], pixel[2], pixel[3] = c.R, c.G, c.B, c.A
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
	var reordered [16]byte
	var texels [16][4]byte
	for y := 0; y < s.height; y += 4 {
		for x := 0; x < s.width; x += 4 {
			start := (y/4)*s.pitch + (x/4)*size
			block := data[start : start+size]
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
			kernel(block, &texels)
			for by := 0; by < min(4, s.height-y); by++ {
				row := img.Pix[(y+by)*img.Stride+x*4:]
				for bx := 0; bx < min(4, s.width-x); bx++ {
					copy(row[bx*4:bx*4+4], texels[by*4+bx][:])
				}
			}
		}
	}
}
