package gxtexture

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"io"
)

func DecodePixels(format PixelFormat, width, height int, data []byte, palette []color.NRGBA) (*image.NRGBA, error) {
	size, err := format.ByteSize(width, height)
	if err != nil {
		return nil, err
	}
	if len(data) < size {
		return nil, io.ErrUnexpectedEOF
	}
	tileWidth, tileHeight, tileBytes := format.Layout()
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y += tileHeight {
		for x := 0; x < width; x += tileWidth {
			tile := data[:tileBytes]
			data = data[tileBytes:]
			if format == CMPR {
				decodeCMPRTile(dst, x, y, tile)
				continue
			}
			tileCols := min(tileWidth, width-x)
			for ty := range min(tileHeight, height-y) {
				offset := (y+ty)*dst.Stride + 4*x
				row := dst.Pix[offset : offset+4*tileCols]
				if tx, err := decodeTileRow(format, row, tile, ty*tileWidth, palette); err != nil {
					return nil, fmt.Errorf("GX pixel (%d,%d): %w", x+tx, y+ty, err)
				}
			}
		}
	}
	return dst, nil
}

// The destination contains only visible texels. The source position still
// uses the full tile width, including any padding at the right edge.
func decodeTileRow(format PixelFormat, dst, tile []byte, start int, palette []color.NRGBA) (int, error) {
	writeRow := func(colorAt func(pos int) color.NRGBA) {
		out := dst
		for pos := start; len(out) >= 4; pos++ {
			putPixel(out, colorAt(pos))
			out = out[4:]
		}
	}
	word := func(pos int) uint16 { return binary.BigEndian.Uint16(tile[2*pos:]) }
	switch format {
	case RGBA8:
		// Each tile stores 16 alpha/red pairs, then 16 green/blue pairs.
		writeRow(func(pos int) color.NRGBA {
			o := 2 * pos
			return color.NRGBA{R: tile[o+1], G: tile[o+32], B: tile[o+33], A: tile[o]}
		})
	case IA8:
		writeRow(func(pos int) color.NRGBA { return DecodeIA8(word(pos)) })
	case RGB565:
		writeRow(func(pos int) color.NRGBA { return DecodeRGB565(word(pos)) })
	case RGB5A3:
		writeRow(func(pos int) color.NRGBA { return DecodeRGB5A3(word(pos)) })
	case I4:
		writeRow(func(pos int) color.NRGBA {
			v := expandGX4(texelNibble(tile, pos))
			return intensity(v, v)
		})
	case I8:
		writeRow(func(pos int) color.NRGBA { return intensity(tile[pos], tile[pos]) })
	case IA4:
		writeRow(func(pos int) color.NRGBA {
			v := tile[pos]
			return intensity(expandGX4(v&15), expandGX4(v>>4))
		})
	case C4, C8, C14X2:
		for x := range len(dst) / 4 {
			var index int
			switch format {
			case C4:
				index = int(texelNibble(tile, start+x))
			case C8:
				index = int(tile[start+x])
			case C14X2:
				index = int(word(start+x) & 0x3fff)
			}
			if index >= len(palette) {
				return x, fmt.Errorf("palette index %d outside %d entries", index, len(palette))
			}
			putPixel(dst[4*x:], palette[index])
		}
	}
	return 0, nil
}

func putPixel(dst []byte, p color.NRGBA) {
	pixel := dst[:4]
	pixel[0], pixel[1], pixel[2], pixel[3] = p.R, p.G, p.B, p.A
}

func texelNibble(tile []byte, position int) uint8 {
	v := tile[position/2]
	if position%2 == 0 {
		return v >> 4
	}
	return v & 0xf
}

func DecodePalette(format PaletteFormat, data []byte) ([]color.NRGBA, error) {
	var decode func(uint16) color.NRGBA
	switch format {
	case PaletteIA8:
		decode = DecodeIA8
	case PaletteRGB565:
		decode = DecodeRGB565
	case PaletteRGB5A3:
		decode = DecodeRGB5A3
	default:
		return nil, fmt.Errorf("unsupported GX palette format %s", format)
	}
	if len(data)%2 != 0 {
		return nil, fmt.Errorf("incomplete GX palette entry")
	}
	palette := make([]color.NRGBA, len(data)/2)
	for i := range palette {
		palette[i] = decode(binary.BigEndian.Uint16(data[2*i:]))
	}
	return palette, nil
}

func intensity(i, a uint8) color.NRGBA {
	return color.NRGBA{R: i, G: i, B: i, A: a}
}

func DecodeIA8(v uint16) color.NRGBA { return intensity(uint8(v), uint8(v>>8)) }

func DecodeRGB565(v uint16) color.NRGBA {
	return color.NRGBA{
		R: expandGX5(uint8(v >> 11)),
		G: expandGX6(uint8(v>>5) & 0x3f),
		B: expandGX5(uint8(v) & 0x1f),
		A: 255,
	}
}

func DecodeRGB5A3(v uint16) color.NRGBA {
	if v&0x8000 != 0 {
		return color.NRGBA{
			R: expandGX5(uint8(v>>10) & 0x1f),
			G: expandGX5(uint8(v>>5) & 0x1f),
			B: expandGX5(uint8(v) & 0x1f),
			A: 255,
		}
	}
	return color.NRGBA{
		R: expandGX4(uint8(v>>8) & 0xf),
		G: expandGX4(uint8(v>>4) & 0xf),
		B: expandGX4(uint8(v) & 0xf),
		A: expandGX3(uint8(v >> 12)),
	}
}

func expandGX3(v uint8) uint8 { return v<<5 | v<<2 | v>>1 }
func expandGX4(v uint8) uint8 { return v<<4 | v }
func expandGX5(v uint8) uint8 { return v<<3 | v>>2 }
func expandGX6(v uint8) uint8 { return v<<2 | v>>4 }

func decodeCMPRTile(dst *image.NRGBA, x, y int, tile []byte) {
	// An 8×8 tile holds four 4×4 blocks, in reading order.
	for i := range 4 {
		left, top := x+4*(i%2), y+4*(i/2)
		block := tile[i*8:]
		colors := CMPRColors(binary.BigEndian.Uint16(block), binary.BigEndian.Uint16(block[2:]))
		width := min(4, dst.Rect.Max.X-left)
		if width <= 0 {
			continue
		}
		for row := range min(4, dst.Rect.Max.Y-top) {
			offset := (top+row)*dst.Stride + 4*left
			out := dst.Pix[offset : offset+4*width]
			indices := block[4+row]
			for range width {
				putPixel(out, colors[indices>>6])
				out = out[4:]
				indices <<= 2
			}
		}
	}
}

func CMPRColors(first, second uint16) [4]color.NRGBA {
	a, b := DecodeRGB565(first), DecodeRGB565(second)
	if first > second {
		return [4]color.NRGBA{a, b, cmprBlend(a, b), cmprBlend(b, a)}
	}
	// Both entries retain the averaged RGB, including the transparent entry.
	mid := color.NRGBA{
		R: uint8((uint16(a.R) + uint16(b.R)) / 2),
		G: uint8((uint16(a.G) + uint16(b.G)) / 2),
		B: uint8((uint16(a.B) + uint16(b.B)) / 2),
		A: 255,
	}
	colors := [4]color.NRGBA{a, b, mid, mid}
	colors[3].A = 0
	return colors
}

func cmprBlend(near, far color.NRGBA) color.NRGBA {
	return color.NRGBA{
		R: uint8((5*uint16(near.R) + 3*uint16(far.R)) / 8),
		G: uint8((5*uint16(near.G) + 3*uint16(far.G)) / 8),
		B: uint8((5*uint16(near.B) + 3*uint16(far.B)) / 8),
		A: 255,
	}
}
