// Package texturebc decodes block-compressed texture samples.
package texturebc

import (
	"encoding/binary"
	"image/color"

	"github.com/rabenauge/picsetgo/internal/ddsbptc"
)

// RGBADecoder selects a kernel that decodes a BC block into row-major RGBA
// texels. BC4 samples are returned as grayscale, and signed normalized
// samples are remapped to the byte range.
func RGBADecoder(format string) func([]byte, *[16][4]byte) {
	switch format {
	case "DXT1", "DXT3", "DXT5":
		return func(block []byte, texels *[16][4]byte) { decodeDXTBlock(block, format, texels) }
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

func decodeDXTBlock(block []byte, fourCC string, texels *[16][4]byte) {
	colorBlock := block[len(block)-8:]
	color0 := binary.LittleEndian.Uint16(colorBlock[:2])
	color1 := binary.LittleEndian.Uint16(colorBlock[2:4])
	palette := dxtPalette(color0, color1, fourCC != "DXT1")
	indices := binary.LittleEndian.Uint32(colorBlock[4:8])
	var alphaBits uint64
	var alphaPalette [8]uint8
	switch fourCC {
	case "DXT3":
		alphaBits = binary.LittleEndian.Uint64(block[:8])
	case "DXT5":
		alphaBits = binary.LittleEndian.Uint64(block[:8]) >> 16
		alphaPalette = dxt5AlphaPalette(block[0], block[1])
	}
	for i := range texels {
		pixel := palette[indices&3]
		switch fourCC {
		case "DXT3":
			pixel.A = uint8(alphaBits&15) * 17
			alphaBits >>= 4
		case "DXT5":
			pixel.A = alphaPalette[alphaBits&7]
			alphaBits >>= 3
		}
		texels[i] = [4]byte{pixel.R, pixel.G, pixel.B, pixel.A}
		indices >>= 2
	}
}

func dxtPalette(color0, color1 uint16, forceFourColors bool) [4]color.NRGBA {
	first := decodeRGB565(color0)
	second := decodeRGB565(color1)
	palette := [4]color.NRGBA{first, second}
	// BC2/BC3 always use four colors, even with equal/reversed endpoints.
	if forceFourColors || color0 > color1 {
		palette[2] = interpolateDXTColor(first, second, 2, 1, 3)
		palette[3] = interpolateDXTColor(first, second, 1, 2, 3)
		return palette
	}
	palette[2] = interpolateDXTColor(first, second, 1, 1, 2)
	palette[3] = color.NRGBA{}
	return palette
}

func decodeRGB565(value uint16) color.NRGBA {
	return color.NRGBA{
		R: uint8((uint32(value>>11) * 255) / 31),
		G: uint8((uint32((value>>5)&0x3f) * 255) / 63),
		B: uint8((uint32(value&0x1f) * 255) / 31),
		A: 255,
	}
}

func interpolateDXTColor(first, second color.NRGBA, firstWeight, secondWeight, divisor uint16) color.NRGBA {
	interpolate := func(a, b uint8) uint8 {
		return uint8((uint16(a)*firstWeight + uint16(b)*secondWeight) / divisor)
	}
	return color.NRGBA{
		R: interpolate(first.R, second.R),
		G: interpolate(first.G, second.G),
		B: interpolate(first.B, second.B),
		A: 255,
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
	r := bcChannel(data[:8], signed)
	if len(data) == 8 {
		for i, v := range r {
			texels[i] = [4]byte{v, v, v, 255}
		}
		return
	}
	g := bcChannel(data[8:], signed)
	for i := range texels {
		texels[i] = [4]byte{r[i], g[i], 0, 255}
	}
}

func bcChannel(block []byte, signed bool) [16]byte {
	palette := dxt5AlphaPalette(block[0], block[1])
	if signed {
		palette = snormPalette(block[0], block[1])
	}
	bits := binary.LittleEndian.Uint64(block) >> 16
	var values [16]byte
	for i := range values {
		values[i] = palette[bits&7]
		bits >>= 3
	}
	return values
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
