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
			for ty := 0; ty < min(tileHeight, height-y); ty++ {
				for tx := 0; tx < min(tileWidth, width-x); tx++ {
					p, err := decodeTexel(format, tile, ty*tileWidth+tx, palette)
					if err != nil {
						return nil, fmt.Errorf("GX pixel (%d,%d): %w", x+tx, y+ty, err)
					}
					dst.SetNRGBA(x+tx, y+ty, p)
				}
			}
		}
	}
	return dst, nil
}

func decodeTexel(format PixelFormat, tile []byte, position int, palette []color.NRGBA) (color.NRGBA, error) {
	var index int
	switch format {
	case I4:
		i := expandGX4(texelNibble(tile, position))
		return intensity(i, i), nil
	case I8:
		i := tile[position]
		return intensity(i, i), nil
	case IA4:
		v := tile[position]
		return intensity(expandGX4(v&0xf), expandGX4(v>>4)), nil
	case IA8:
		return DecodeIA8(binary.BigEndian.Uint16(tile[2*position:])), nil
	case RGB565:
		return DecodeRGB565(binary.BigEndian.Uint16(tile[2*position:])), nil
	case RGB5A3:
		return DecodeRGB5A3(binary.BigEndian.Uint16(tile[2*position:])), nil
	case RGBA8:
		// Each tile stores 16 alpha/red pairs followed by 16 green/blue pairs.
		off := 2 * position
		return color.NRGBA{R: tile[off+1], G: tile[off+32], B: tile[off+33], A: tile[off]}, nil
	case C4:
		index = int(texelNibble(tile, position))
	case C8:
		index = int(tile[position])
	case C14X2:
		index = int(binary.BigEndian.Uint16(tile[2*position:]) & 0x3fff)
	default:
		return color.NRGBA{}, fmt.Errorf("unsupported texel format %s", format)
	}
	if index >= len(palette) {
		return color.NRGBA{}, fmt.Errorf("palette index %d outside %d entries", index, len(palette))
	}
	return palette[index], nil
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
		for row := 0; row < min(4, dst.Rect.Max.Y-top); row++ {
			indices := block[4+row]
			for col := 0; col < min(4, dst.Rect.Max.X-left); col++ {
				p := colors[indices>>6]
				dst.SetNRGBA(left+col, top+row, p)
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
