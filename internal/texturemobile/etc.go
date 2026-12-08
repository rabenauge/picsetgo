package texturemobile

import "encoding/binary"

// The Khronos Data Format Specification, "ETC2 Compressed Texture Image
// Formats", defines these tables, mode bits and column-major texel selectors.
var etcModifier = [8][4]int{
	{2, 8, -2, -8}, {5, 17, -5, -17}, {9, 29, -9, -29}, {13, 42, -13, -42},
	{18, 60, -18, -60}, {24, 80, -24, -80}, {33, 106, -33, -106}, {47, 183, -47, -183},
}

var etcDistance = [8]int{3, 6, 11, 16, 23, 32, 41, 64}

type etcColor [3]int
type etcPalette [4][4]byte

func etcClamp(v int) byte { return byte(min(255, max(0, v))) }

func (c etcColor) shade(offset int) [4]byte {
	return [4]byte{etcClamp(c[0] + offset), etcClamp(c[1] + offset), etcClamp(c[2] + offset), 255}
}

func decodeETC(f Format, src []byte, dst *[16][4]byte) {
	switch f {
	case EACR, EACRSigned, EACRG, EACRGSigned:
		for i := range dst {
			dst[i] = [4]byte{0, 0, 0, 255}
		}
		decodeEACChannel(f, src, 0, dst)
		if f == EACRG || f == EACRGSigned {
			decodeEACChannel(f, src[8:], 1, dst)
		}
	case ETC2RGBA:
		decodeETCColor(f, src[8:], dst)
		decodeEACChannel(f, src, 3, dst)
	default:
		decodeETCColor(f, src, dst)
	}
}

func decodeETCColor(f Format, src []byte, dst *[16][4]byte) {
	var base [2]etcColor
	punch := f == ETC2A1 && src[3]&2 == 0
	if f != ETC2A1 && src[3]&2 == 0 {
		for c, b := range src[:3] {
			base[0][c], base[1][c] = int(b>>4)*17, int(b&15)*17
		}
	} else {
		// In ETC2, differential endpoint overflow selects an alternate mode.
		for c, b := range src[:3] {
			first := int(b >> 3)
			second := first + int(int8(b<<5)>>5)
			if f != ETC1 && (second < 0 || second > 31) {
				if c == 2 {
					decodeETCPlanar(binary.BigEndian.Uint64(src), dst)
					return
				}
				var palette etcPalette
				header := binary.BigEndian.Uint32(src)
				if c == 0 {
					palette = etcTPalette(header)
				} else {
					palette = etcHPalette(header)
				}
				if punch {
					palette[2] = [4]byte{}
				}
				etcSelect(src, [2]etcPalette{palette, palette}, dst)
				return
			}
			base[0][c] = first<<3 | first>>2
			base[1][c] = second<<3 | second>>2
		}
	}
	var palettes [2]etcPalette
	for i, color := range base {
		table := etcModifier[src[3]>>(5-3*i)&7]
		if punch {
			table[0] = 0
		}
		for j, m := range table {
			palettes[i][j] = color.shade(m)
		}
		if punch {
			palettes[i][2] = [4]byte{}
		}
	}
	etcSelect(src, palettes, dst)
}

func etcSelect(src []byte, palettes [2]etcPalette, dst *[16][4]byte) {
	indices := binary.BigEndian.Uint32(src[4:])
	for x := range 4 {
		for y := range 4 {
			half := x / 2
			if src[3]&1 != 0 {
				half = y / 2
			}
			selector := indices&1 | (indices>>15)&2
			dst[y*4+x] = palettes[half][selector]
			indices >>= 1
		}
	}
}

func etcRGB444(bits uint32) etcColor {
	return etcColor{int(bits>>8&15) * 17, int(bits>>4&15) * 17, int(bits&15) * 17}
}

func etcTPalette(h uint32) etcPalette {
	red := (h>>25)&12 | (h>>24)&3
	first := etcRGB444(red<<8 | (h>>16)&255)
	second := etcRGB444(h >> 4)
	d := etcDistance[(h>>1)&6|h&1]
	return etcPalette{first.shade(0), second.shade(d), second.shade(0), second.shade(-d)}
}

func etcHPalette(h uint32) etcPalette {
	// The relative order of the packed RGB endpoints supplies distance bit 0.
	firstRGB := (h>>19)&0xfe0 | (h>>16)&0x18 | (h>>15)&7
	secondRGB := (h >> 3) & 0xfff
	distance := (h & 4) | (h&1)<<1
	if firstRGB >= secondRGB {
		distance++
	}
	first, second := etcRGB444(firstRGB), etcRGB444(secondRGB)
	d := etcDistance[distance]
	return etcPalette{first.shade(d), first.shade(-d), second.shade(d), second.shade(-d)}
}

func etcRGB676(r, g, b uint64) etcColor {
	return etcColor{int(r<<2 | r>>4), int(g<<1 | g>>6), int(b<<2 | b>>4)}
}

func decodeETCPlanar(bits uint64, dst *[16][4]byte) {
	origin := etcRGB676(bits>>57&63, bits>>50&64|bits>>49&63, bits>>43&32|bits>>40&24|bits>>39&7)
	horizontal := etcRGB676(bits>>33&62|bits>>32&1, bits>>25&127, bits>>19&63)
	vertical := etcRGB676(bits>>13&63, bits>>6&127, bits&63)
	for y := range 4 {
		for x := range 4 {
			var color etcColor
			for c, v := range origin {
				color[c] = (4*v + x*(horizontal[c]-v) + y*(vertical[c]-v) + 2) >> 2
			}
			dst[y*4+x] = color.shade(0)
		}
	}
}

var eacModifier = [16][8]int{
	{-3, -6, -9, -15, 2, 5, 8, 14}, {-3, -7, -10, -13, 2, 6, 9, 12},
	{-2, -5, -8, -13, 1, 4, 7, 12}, {-2, -4, -6, -13, 1, 3, 5, 12},
	{-3, -6, -8, -12, 2, 5, 7, 11}, {-3, -7, -9, -11, 2, 6, 8, 10},
	{-4, -7, -8, -11, 3, 6, 7, 10}, {-3, -5, -8, -11, 2, 4, 7, 10},
	{-2, -6, -8, -10, 1, 5, 7, 9}, {-2, -5, -8, -10, 1, 4, 7, 9},
	{-2, -4, -8, -10, 1, 3, 7, 9}, {-2, -5, -7, -10, 1, 4, 6, 9},
	{-3, -4, -7, -10, 2, 3, 6, 9}, {-1, -2, -3, -10, 0, 1, 2, 9},
	{-4, -6, -8, -9, 3, 5, 7, 8}, {-3, -5, -7, -9, 2, 4, 6, 8},
}

func decodeEACChannel(f Format, src []byte, channel int, dst *[16][4]byte) {
	var palette [8]byte
	base, multiplier := int(src[0]), int(src[1]>>4)
	for i, m := range eacModifier[src[1]&15] {
		switch f {
		case ETC2RGBA:
			palette[i] = etcClamp(base + m*multiplier)
		case EACRSigned, EACRGSigned:
			v := 8*max(-127, int(int8(src[0]))) + m*max(1, 8*multiplier)
			v = min(1023, max(-1023, v))
			palette[i] = byte(((v+1023)*255 + 1023) / 2046)
		default:
			v := min(2047, max(0, 8*base+4+m*max(1, 8*multiplier)))
			palette[i] = byte((v*255 + 1023) / 2047)
		}
	}
	indices := binary.BigEndian.Uint64(src)
	for x := range 4 {
		for y := range 4 {
			dst[4*y+x][channel] = palette[indices>>45&7]
			indices <<= 3
		}
	}
}
