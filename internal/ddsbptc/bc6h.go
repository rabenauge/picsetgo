// Package ddsbptc decodes BC6H and BC7 texture blocks into 4×4 texel arrays.
package ddsbptc

// BC6H stores four by four texels of three half floats in sixteen bytes. A
// block is one of fourteen modes, named by two or five bits at its front: the
// first ten cut the block into two regions of one of 32 partitions, the last
// four keep it whole. A mode decides how many bits the endpoints get, and
// whether all but the first are stored as differences from it.
//
// The specification requires BC6H to decode bit exactly; this decoder follows
// section 19.5.13 of the Direct3D 11.3 functional specification. Its table of
// where each mode keeps each bit of its endpoints, which the specification
// only gives as a figure, is Pillow's (MIT-CMU), checked bit for bit against
// bcdec's (MIT or public domain) by the tests.

// bc6Mode is what a BC6H mode stores.
type bc6Mode struct {
	regions     int
	transformed bool // endpoints after the first are differences from it

	// endpointBits is the precision of the first endpoint; red, green and
	// blue that of the others, which is less when they are differences.
	endpointBits     uint
	red, green, blue uint
}

var bc6Modes = [14]bc6Mode{
	{2, true, 10, 5, 5, 5},
	{2, true, 7, 6, 6, 6},
	{2, true, 11, 5, 4, 4},
	{2, true, 11, 4, 5, 4},
	{2, true, 11, 4, 4, 5},
	{2, true, 9, 5, 5, 5},
	{2, true, 8, 6, 5, 5},
	{2, true, 8, 5, 6, 5},
	{2, true, 8, 5, 5, 6},
	{2, false, 6, 6, 6, 6},
	{1, false, 10, 10, 10, 10},
	{1, true, 11, 9, 9, 9},
	{1, true, 12, 8, 8, 8},
	{1, true, 16, 4, 4, 4},
}

// bc6Layout says, for each bit of a mode's endpoint data in the order the
// block stores it, which value and which bit of it the bit is: the value in
// the high four bits, the bit in the low four. The values are the red, green
// and blue of the four endpoints in turn: the first region's two, w and x,
// then the second's, y and z.
var bc6Layout = [14][]uint8{
	{116, 132, 180, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 16, 17,
		18, 19, 20, 21, 22, 23, 24, 25, 32, 33, 34, 35, 36, 37, 38,
		39, 40, 41, 48, 49, 50, 51, 52, 164, 112, 113, 114, 115, 64, 65,
		66, 67, 68, 176, 160, 161, 162, 163, 80, 81, 82, 83, 84, 177, 128,
		129, 130, 131, 96, 97, 98, 99, 100, 178, 144, 145, 146, 147, 148, 179},
	{117, 164, 165, 0, 1, 2, 3, 4, 5, 6, 176, 177, 132, 16, 17,
		18, 19, 20, 21, 22, 133, 178, 116, 32, 33, 34, 35, 36, 37, 38,
		179, 181, 180, 48, 49, 50, 51, 52, 53, 112, 113, 114, 115, 64, 65,
		66, 67, 68, 69, 160, 161, 162, 163, 80, 81, 82, 83, 84, 85, 128,
		129, 130, 131, 96, 97, 98, 99, 100, 101, 144, 145, 146, 147, 148, 149},
	{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 16, 17, 18, 19, 20,
		21, 22, 23, 24, 25, 32, 33, 34, 35, 36, 37, 38, 39, 40, 41,
		48, 49, 50, 51, 52, 10, 112, 113, 114, 115, 64, 65, 66, 67, 26,
		176, 160, 161, 162, 163, 80, 81, 82, 83, 42, 177, 128, 129, 130, 131,
		96, 97, 98, 99, 100, 178, 144, 145, 146, 147, 148, 179},
	{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 16, 17, 18, 19, 20,
		21, 22, 23, 24, 25, 32, 33, 34, 35, 36, 37, 38, 39, 40, 41,
		48, 49, 50, 51, 10, 164, 112, 113, 114, 115, 64, 65, 66, 67, 68,
		26, 160, 161, 162, 163, 80, 81, 82, 83, 42, 177, 128, 129, 130, 131,
		96, 97, 98, 99, 176, 178, 144, 145, 146, 147, 116, 179},
	{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 16, 17, 18, 19, 20,
		21, 22, 23, 24, 25, 32, 33, 34, 35, 36, 37, 38, 39, 40, 41,
		48, 49, 50, 51, 10, 132, 112, 113, 114, 115, 64, 65, 66, 67, 26,
		176, 160, 161, 162, 163, 80, 81, 82, 83, 84, 42, 128, 129, 130, 131,
		96, 97, 98, 99, 177, 178, 144, 145, 146, 147, 180, 179},
	{0, 1, 2, 3, 4, 5, 6, 7, 8, 132, 16, 17, 18, 19, 20,
		21, 22, 23, 24, 116, 32, 33, 34, 35, 36, 37, 38, 39, 40, 180,
		48, 49, 50, 51, 52, 164, 112, 113, 114, 115, 64, 65, 66, 67, 68,
		176, 160, 161, 162, 163, 80, 81, 82, 83, 84, 177, 128, 129, 130, 131,
		96, 97, 98, 99, 100, 178, 144, 145, 146, 147, 148, 179},
	{0, 1, 2, 3, 4, 5, 6, 7, 164, 132, 16, 17, 18, 19, 20,
		21, 22, 23, 178, 116, 32, 33, 34, 35, 36, 37, 38, 39, 179, 180,
		48, 49, 50, 51, 52, 53, 112, 113, 114, 115, 64, 65, 66, 67, 68,
		176, 160, 161, 162, 163, 80, 81, 82, 83, 84, 177, 128, 129, 130, 131,
		96, 97, 98, 99, 100, 101, 144, 145, 146, 147, 148, 149},
	{0, 1, 2, 3, 4, 5, 6, 7, 176, 132, 16, 17, 18, 19, 20,
		21, 22, 23, 117, 116, 32, 33, 34, 35, 36, 37, 38, 39, 165, 180,
		48, 49, 50, 51, 52, 164, 112, 113, 114, 115, 64, 65, 66, 67, 68,
		69, 160, 161, 162, 163, 80, 81, 82, 83, 84, 177, 128, 129, 130, 131,
		96, 97, 98, 99, 100, 178, 144, 145, 146, 147, 148, 179},
	{0, 1, 2, 3, 4, 5, 6, 7, 177, 132, 16, 17, 18, 19, 20,
		21, 22, 23, 133, 116, 32, 33, 34, 35, 36, 37, 38, 39, 181, 180,
		48, 49, 50, 51, 52, 164, 112, 113, 114, 115, 64, 65, 66, 67, 68,
		176, 160, 161, 162, 163, 80, 81, 82, 83, 84, 85, 128, 129, 130, 131,
		96, 97, 98, 99, 100, 178, 144, 145, 146, 147, 148, 179},
	{0, 1, 2, 3, 4, 5, 164, 176, 177, 132, 16, 17, 18, 19, 20,
		21, 117, 133, 178, 116, 32, 33, 34, 35, 36, 37, 165, 179, 181, 180,
		48, 49, 50, 51, 52, 53, 112, 113, 114, 115, 64, 65, 66, 67, 68,
		69, 160, 161, 162, 163, 80, 81, 82, 83, 84, 85, 128, 129, 130, 131,
		96, 97, 98, 99, 100, 101, 144, 145, 146, 147, 148, 149},
	{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25,
		32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 48, 49, 50, 51, 52, 53, 54, 55, 56, 57,
		64, 65, 66, 67, 68, 69, 70, 71, 72, 73, 80, 81, 82, 83, 84, 85, 86, 87, 88, 89},
	{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25,
		32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 48, 49, 50, 51, 52, 53, 54, 55, 56, 10,
		64, 65, 66, 67, 68, 69, 70, 71, 72, 26, 80, 81, 82, 83, 84, 85, 86, 87, 88, 42},
	{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25,
		32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 48, 49, 50, 51, 52, 53, 54, 55, 11, 10,
		64, 65, 66, 67, 68, 69, 70, 71, 27, 26, 80, 81, 82, 83, 84, 85, 86, 87, 43, 42},
	{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25,
		32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 48, 49, 50, 51, 15, 14, 13, 12, 11, 10,
		64, 65, 66, 67, 31, 30, 29, 28, 27, 26, 80, 81, 82, 83, 47, 46, 45, 44, 43, 42},
}

// halfOne is 1.0 as a half float, BC6H's alpha.
const halfOne = 0x3c00

// bc6Bits reads count bits of a block from bit position at, the first bit the
// lowest of the first byte.
func bc6Bits(block []byte, at, count uint) uint32 {
	var value uint32

	for bit := range count {
		position := at + bit
		value |= uint32(block[position/8]>>(position%8)&1) << bit
	}

	return value
}

// DecodeBC6H decodes a BC6H block into the half floats of its texels: red,
// green, blue and an alpha of 1.
func DecodeBC6H(block []byte, signed bool, texels *[16][4]uint16) {
	// Two bits name the first two modes; five the rest, of which the low
	// two say whether the block has one region or two.
	start := uint(2)
	mode := int(block[0] & 3)

	if mode >= 2 {
		start = 5
		code := int(block[0] & 0x1f)

		if code&3 == 2 {
			mode = 2 + code>>2
		} else {
			mode = 10 + code>>2
		}
	}

	if mode >= len(bc6Modes) {
		// The four reserved modes decode to zero, with alpha still 1.
		for texel := range texels {
			texels[texel] = [4]uint16{0, 0, 0, halfOne}
		}

		return
	}

	info := bc6Modes[mode]
	layout := bc6Layout[mode]

	// The endpoints' red, green and blue, w, x, y and z in turn.
	var endpoints [12]int32

	for index, code := range layout {
		endpoints[code>>4] |= int32(bc6Bits(block, start+uint(index), 1)) << (code & 15)
	}

	at := start + uint(len(layout))

	var partition uint32
	if info.regions == 2 {
		partition = bc6Bits(block, at, 5)
		at += 5
	}

	count := info.regions * 6
	deltas := [3]uint{info.red, info.green, info.blue}

	// Section 19.5.13.6: the first endpoint is signed if the format is; the
	// others if the format is or they are differences.
	if signed {
		for channel := range 3 {
			endpoints[channel] = signExtend(endpoints[channel], info.endpointBits)
		}
	}

	if signed || info.transformed {
		for index := 3; index < count; index++ {
			endpoints[index] = signExtend(endpoints[index], deltas[index%3])
		}
	}

	// Section 19.5.13.7: differences are added to the first endpoint and
	// wrap within its precision, then are signed again for a signed format.
	if info.transformed {
		mask := int32(1)<<info.endpointBits - 1

		for index := 3; index < count; index++ {
			endpoints[index] = (endpoints[index] + endpoints[index%3]) & mask

			if signed {
				endpoints[index] = signExtend(endpoints[index], info.endpointBits)
			}
		}
	}

	for index := range count {
		endpoints[index] = unquantize(endpoints[index], info.endpointBits, signed)
	}

	indexBits, weights := uint(4), bc7Weights4[:]
	if info.regions == 2 {
		indexBits, weights = 3, bc7Weights3[:]
	}

	// BC6H's partitions are the first 32 of BC7's of two subsets, anchors
	// and all.
	subsetOf := subsetTable(info.regions, partition)

	for texel := range 16 {
		bits := indexBits
		if subsetOf[texel]&anchorFlag != 0 {
			bits--
		}

		weight := weights[bc6Bits(block, at, bits)]
		at += bits

		region := int(subsetOf[texel]&subsetMask) * 6

		for channel := range 3 {
			low, high := endpoints[region+channel], endpoints[region+3+channel]
			texels[texel][channel] = finishUnquantize((low*(64-weight)+high*weight+32)>>6, signed)
		}

		texels[texel][3] = halfOne
	}
}

// signExtend reads the low bits of a value as a two's complement number.
func signExtend(value int32, bits uint) int32 {
	shift := 32 - bits

	return value << shift >> shift
}

// unquantize widens an endpoint to the range interpolation works in, as
// section 19.5.13.9 defines it: 0 to 0xffff unsigned, -0x7fff to 0x7fff
// signed, its final scaling left to finishUnquantize.
func unquantize(value int32, bits uint, signed bool) int32 {
	if !signed {
		switch {
		case bits >= 15:
			return value
		case value == 0:
			return 0
		case value == 1<<bits-1:
			return 0xffff
		}

		return (value<<16 + 0x8000) >> bits
	}

	if bits >= 16 {
		return value
	}

	negative := value < 0
	if negative {
		value = -value
	}

	var out int32

	switch {
	case value == 0:
		out = 0
	case value >= 1<<(bits-1)-1:
		out = 0x7fff
	default:
		out = (value<<15 + 0x4000) >> (bits - 1)
	}

	if negative {
		out = -out
	}

	return out
}

// finishUnquantize scales an interpolated value into the range of a half
// float, by 31/64 unsigned and 31/32 signed, and returns the half's bits, as
// section 19.5.13.10 defines it.
func finishUnquantize(value int32, signed bool) uint16 {
	if !signed {
		return uint16(value * 31 >> 6)
	}

	// The sign is taken after scaling, as the specification takes it: a
	// small negative value scales to a magnitude of 0, which is +0, not -0.
	if value < 0 {
		if magnitude := -value * 31 >> 5; magnitude != 0 {
			return 0x8000 | uint16(magnitude)
		}

		return 0
	}

	return uint16(value * 31 >> 5)
}
