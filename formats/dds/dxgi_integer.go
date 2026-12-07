package dds

import (
	"encoding/binary"
	"image"
	"image/color"
	"math/bits"
)

// Linear integer formats retain the DXGI channel assignments. For example,
// R8 supplies red only. Missing color channels are zero and missing alpha is one.
var dxgiIntegers = map[uint32]dxgiPixelFormat{
	3:   linearInteger("R32G32B32A32_UINT", 4, 32, unsignedInteger),
	4:   linearInteger("R32G32B32A32_SINT", 4, 32, signedInteger),
	7:   linearInteger("R32G32B32_UINT", 3, 32, unsignedInteger),
	8:   linearInteger("R32G32B32_SINT", 3, 32, signedInteger),
	11:  linearInteger("R16G16B16A16_UNORM", 4, 16, unsignedInteger),
	12:  linearInteger("R16G16B16A16_UINT", 4, 16, unsignedInteger),
	13:  linearInteger("R16G16B16A16_SNORM", 4, 16, signedNormalized),
	14:  linearInteger("R16G16B16A16_SINT", 4, 16, signedInteger),
	17:  linearInteger("R32G32_UINT", 2, 32, unsignedInteger),
	18:  linearInteger("R32G32_SINT", 2, 32, signedInteger),
	24:  packedInteger("R10G10B10A2_UNORM", 4, 65535, 0x3ff, 0xffc00, 0x3ff00000, 0xc0000000),
	25:  packedInteger("R10G10B10A2_UINT", 4, 65535, 0x3ff, 0xffc00, 0x3ff00000, 0xc0000000),
	28:  linearInteger("R8G8B8A8_UNORM", 4, 8, unsignedInteger),
	29:  linearInteger("R8G8B8A8_UNORM_SRGB", 4, 8, unsignedInteger),
	30:  linearInteger("R8G8B8A8_UINT", 4, 8, unsignedInteger),
	31:  linearInteger("R8G8B8A8_SNORM", 4, 8, signedNormalized),
	32:  linearInteger("R8G8B8A8_SINT", 4, 8, signedInteger),
	35:  linearInteger("R16G16_UNORM", 2, 16, unsignedInteger),
	36:  linearInteger("R16G16_UINT", 2, 16, unsignedInteger),
	37:  linearInteger("R16G16_SNORM", 2, 16, signedNormalized),
	38:  linearInteger("R16G16_SINT", 2, 16, signedInteger),
	42:  linearInteger("R32_UINT", 1, 32, unsignedInteger),
	43:  linearInteger("R32_SINT", 1, 32, signedInteger),
	49:  linearInteger("R8G8_UNORM", 2, 8, unsignedInteger),
	50:  linearInteger("R8G8_UINT", 2, 8, unsignedInteger),
	51:  linearInteger("R8G8_SNORM", 2, 8, signedNormalized),
	52:  linearInteger("R8G8_SINT", 2, 8, signedInteger),
	56:  linearInteger("R16_UNORM", 1, 16, unsignedInteger),
	57:  linearInteger("R16_UINT", 1, 16, unsignedInteger),
	58:  linearInteger("R16_SNORM", 1, 16, signedNormalized),
	59:  linearInteger("R16_SINT", 1, 16, signedInteger),
	61:  linearInteger("R8_UNORM", 1, 8, unsignedInteger),
	62:  linearInteger("R8_UINT", 1, 8, unsignedInteger),
	63:  linearInteger("R8_SNORM", 1, 8, signedNormalized),
	64:  linearInteger("R8_SINT", 1, 8, signedInteger),
	65:  packedInteger("A8_UNORM", 1, 255, 0, 0, 0, 0xff),
	85:  packedInteger("B5G6R5_UNORM", 2, 255, 0xf800, 0x07e0, 0x001f, 0),
	86:  packedInteger("B5G5R5A1_UNORM", 2, 255, 0x7c00, 0x03e0, 0x001f, 0x8000),
	87:  packedInteger("B8G8R8A8_UNORM", 4, 255, 0xff0000, 0xff00, 0xff, 0xff000000),
	88:  packedInteger("B8G8R8X8_UNORM", 4, 255, 0xff0000, 0xff00, 0xff, 0),
	91:  packedInteger("B8G8R8A8_UNORM_SRGB", 4, 255, 0xff0000, 0xff00, 0xff, 0xff000000),
	93:  packedInteger("B8G8R8X8_UNORM_SRGB", 4, 255, 0xff0000, 0xff00, 0xff, 0),
	115: packedInteger("B4G4R4A4_UNORM", 2, 255, 0x0f00, 0x00f0, 0x000f, 0xf000),
}

func integerDXGI(id uint32) (dxgiPixelFormat, bool) {
	format, ok := dxgiIntegers[id]
	return format, ok
}

type integerEncoding int

const (
	unsignedInteger integerEncoding = iota
	signedInteger
	signedNormalized
)

func readIntegerWord(p []byte) uint32 {
	switch len(p) {
	case 1:
		return uint32(p[0])
	case 2:
		return uint32(binary.LittleEndian.Uint16(p))
	default:
		return binary.LittleEndian.Uint32(p)
	}
}

// scaleInteger projects the complete input range onto the display range.
func scaleInteger(value, inputMax uint32, outputMax uint16) uint16 {
	return uint16((uint64(value)*uint64(outputMax) + uint64(inputMax/2)) / uint64(inputMax))
}

func linearInteger(name string, channels, channelBits int, encoding integerEncoding) dxgiPixelFormat {
	step := channelBits / 8
	inputMax := uint32(1)<<channelBits - 1
	sign := uint32(1) << (channelBits - 1)
	if encoding == signedNormalized {
		inputMax-- // SNORM assigns both lowest signed codes to -1.
	}
	outputMax := uint16(255)
	if channelBits > 8 {
		outputMax = 65535
	}
	return integerPixelFormat(name, channels*step, outputMax, func(p []byte) [4]uint16 {
		out := [4]uint16{3: outputMax}
		for i := range channels {
			value := readIntegerWord(p[:step])
			p = p[step:]
			if encoding != unsignedInteger {
				value ^= sign // Map the signed minimum to zero, preserving order.
				if encoding == signedNormalized {
					value = max(value, 1) - 1
				}
			}
			out[i] = scaleInteger(value, inputMax, outputMax)
		}
		return out
	})
}

func packedInteger(name string, size int, outputMax uint16, r, g, b, a uint32) dxgiPixelFormat {
	masks := [4]uint32{r, g, b, a}
	var shifts [4]int
	var maxima [4]uint32
	for i, mask := range masks {
		shifts[i] = bits.TrailingZeros32(mask)
		maxima[i] = mask >> shifts[i]
	}
	return integerPixelFormat(name, size, outputMax, func(p []byte) [4]uint16 {
		word := readIntegerWord(p)
		out := [4]uint16{3: outputMax}
		for i, mask := range masks {
			if mask != 0 {
				out[i] = scaleInteger((word&mask)>>shifts[i], maxima[i], outputMax)
			}
		}
		return out
	})
}

func integerPixelFormat(name string, size int, outputMax uint16, unpack func([]byte) [4]uint16) dxgiPixelFormat {
	model := color.NRGBAModel
	if outputMax == 65535 {
		model = color.NRGBA64Model
	}
	decode := func(src *surfaceData, mip mipSurface, _, _ uint32) (image.Image, error) {
		var img image.Image
		var raster []byte
		err := readTexelRows(src, mip, size, func(start int, pixels []byte) {
			if img == nil {
				bounds := image.Rect(0, 0, mip.Width, mip.Height)
				if outputMax == 65535 {
					p := image.NewNRGBA64(bounds)
					img, raster = p, p.Pix
				} else {
					p := image.NewNRGBA(bounds)
					img, raster = p, p.Pix
				}
			}
			for len(pixels) > 0 {
				rgba := unpack(pixels[:size])
				if outputMax == 65535 {
					for i, v := range rgba {
						binary.BigEndian.PutUint16(raster[start*8+i*2:], v)
					}
				} else {
					for i, v := range rgba {
						raster[start*4+i] = byte(v)
					}
				}
				start++
				pixels = pixels[size:]
			}
		})
		if err != nil {
			return nil, err
		}
		return img, nil
	}
	return dxgiPixelFormat{name: name, bytes: size, model: model, decode: decode}
}
