// Package texturebc encodes and decodes block-compressed texture samples.
package texturebc

import (
	"encoding/binary"

	"github.com/rabenauge/picsetgo/internal/ddsbptc"
)

// RGBADecoder selects a kernel that decodes a BC block into row-major RGBA
// texels. BC4 samples are returned as grayscale, and signed normalized
// samples are remapped to the byte range.
func RGBADecoder(format string) func([]byte, *[16][4]byte) {
	switch format {
	case "DXT1":
		return decodeDXT1
	case "DXT3":
		return decodeDXT3
	case "DXT5":
		return decodeDXT5
	case "BC4_UNORM", "BC5_UNORM":
		return func(block []byte, texels *[16][4]byte) { decodeBC45(block, false, texels) }
	case "BC4_SNORM", "BC5_SNORM":
		return func(block []byte, texels *[16][4]byte) { decodeBC45(block, true, texels) }
	case "BC7":
		return ddsbptc.DecodeBC7
	default:
		panic("unsupported BC format: " + format)
	}
}

func decodeDXT1(block []byte, texels *[16][4]byte) {
	decodeDXTColors(block, false, texels)
}

func decodeDXT3(block []byte, texels *[16][4]byte) {
	decodeDXTColors(block[8:], true, texels)
	alpha := binary.LittleEndian.Uint64(block)
	for i := range texels {
		texels[i][3] = byte(alpha&15) * 17
		alpha >>= 4
	}
}

func decodeDXT5(block []byte, texels *[16][4]byte) {
	decodeDXTColors(block[8:], true, texels)
	alpha := dxt5AlphaPalette(block[0], block[1])
	bits := binary.LittleEndian.Uint64(block) >> 16
	for i := range texels {
		texels[i][3] = alpha[bits&7]
		bits >>= 3
	}
}

func decodeDXTColors(block []byte, forceFourColors bool, texels *[16][4]byte) {
	color0 := binary.LittleEndian.Uint16(block[:2])
	color1 := binary.LittleEndian.Uint16(block[2:4])
	palette := dxtPalette(color0, color1, forceFourColors)
	bits := binary.LittleEndian.Uint32(block[4:8])
	for i := range texels {
		texels[i] = palette[bits&3]
		bits >>= 2
	}
}

func dxtPalette(color0, color1 uint16, forceFourColors bool) [4][4]byte {
	first, second := decodeRGB565(color0), decodeRGB565(color1)
	palette := [4][4]byte{first, second}
	// BC2/BC3 always use four colors, even with equal/reversed endpoints.
	if forceFourColors || color0 > color1 {
		for c := range 3 {
			a, b := uint16(first[c]), uint16(second[c])
			palette[2][c] = byte((2*a + b) / 3)
			palette[3][c] = byte((a + 2*b) / 3)
		}
		palette[2][3], palette[3][3] = 255, 255
	} else {
		for c := range 3 {
			palette[2][c] = byte((uint16(first[c]) + uint16(second[c])) / 2)
		}
		palette[2][3] = 255
	}
	return palette
}

func decodeRGB565(value uint16) [4]byte {
	return [4]byte{
		uint8((uint32(value>>11) * 255) / 31),
		uint8((uint32((value>>5)&0x3f) * 255) / 63),
		uint8((uint32(value&0x1f) * 255) / 31),
		255,
	}
}

func dxt5AlphaPalette(alpha0, alpha1 uint8) [8]uint8 {
	palette := [8]uint8{alpha0, alpha1}
	// Use uint16 arithmetic: the weighted sum can exceed one byte.
	a0, a1 := uint16(alpha0), uint16(alpha1)
	if alpha0 > alpha1 {
		for i := uint16(2); i < 8; i++ {
			palette[i] = uint8(((8-i)*a0 + (i-1)*a1) / 7)
		}
	} else {
		for i := uint16(2); i < 6; i++ {
			palette[i] = uint8(((6-i)*a0 + (i-1)*a1) / 5)
		}
		palette[6], palette[7] = 0, 255
	}
	return palette
}

func decodeBC45(data []byte, signed bool, texels *[16][4]byte) {
	red, redBits := bcChannel(data[:8], signed)
	if len(data) == 8 {
		for i := range texels {
			v := red[redBits&7]
			texels[i] = [4]byte{v, v, v, 255}
			redBits >>= 3
		}
		return
	}
	green, greenBits := bcChannel(data[8:], signed)
	for i := range texels {
		texels[i] = [4]byte{red[redBits&7], green[greenBits&7], 0, 255}
		redBits >>= 3
		greenBits >>= 3
	}
}

func bcChannel(block []byte, signed bool) ([8]byte, uint64) {
	bits := binary.LittleEndian.Uint64(block) >> 16
	if signed {
		return snormPalette(block[0], block[1]), bits
	}
	return dxt5AlphaPalette(block[0], block[1]), bits
}

func snormPalette(first, second byte) [8]byte {
	a, b := max(-127, int(int8(first))), max(-127, int(int8(second)))
	toByte := func(n, d int) byte { return byte(((n+127*d)*255 + 127*d) / (254 * d)) }
	out := [8]byte{toByte(a, 1), toByte(b, 1)}
	if a > b {
		for i := 2; i < 8; i++ {
			out[i] = toByte((8-i)*a+(i-1)*b, 7)
		}
	} else {
		for i := 2; i < 6; i++ {
			out[i] = toByte((6-i)*a+(i-1)*b, 5)
		}
		out[6], out[7] = 0, 255
	}
	return out
}
