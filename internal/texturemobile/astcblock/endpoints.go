// Adapted from go-astc-encoder and Arm astcenc under Apache-2.0. See NOTICE.
package astcblock

// Endpoint formats. Values are specified by ASTC and must not be reordered.
const (
	fmtLuminance      = 0
	fmtLuminanceDelta = 1

	fmtLuminanceAlpha      = 4
	fmtLuminanceAlphaDelta = 5
	fmtRGBScale            = 6

	fmtRGB           = 8
	fmtRGBDelta      = 9
	fmtRGBScaleAlpha = 10

	fmtRGBA      = 12
	fmtRGBADelta = 13
)

type int4 [4]int

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func haddRGB(v int4) int { return v[0] + v[1] + v[2] }

func uncontractColor(input int4) int4 {
	blue := input[2]
	input[0] = (input[0] + blue) >> 1
	input[1] = (input[1] + blue) >> 1
	return input
}

func bitTransferSigned(input0, input1 int4) (int4, int4) {
	// Ported from bit_transfer_signed() in Source/astcenc_vecmathlib_common_4.h.
	for i := 0; i < 4; i++ {
		input1[i] = (input1[i] >> 1) | (input0[i] & 0x80)
		input0[i] = (input0[i] >> 1) & 0x3F
		if (input0[i] & 0x20) != 0 {
			input0[i] -= 0x40
		}
	}
	return input0, input1
}

func rgbaDeltaUnpack(input0, input1 int4) (output0, output1 int4) {
	// Ported from rgba_delta_unpack() in Source/astcenc_color_unquantize.cpp.
	input1, input0 = bitTransferSigned(input1, input0)

	rgbSum := haddRGB(input1)
	for i := 0; i < 4; i++ {
		input1[i] = input1[i] + input0[i]
	}

	if rgbSum < 0 {
		input0 = uncontractColor(input0)
		input1 = uncontractColor(input1)
		input0, input1 = input1, input0
	}

	for i := 0; i < 4; i++ {
		output0[i] = clampInt(input0[i], 0, 255)
		output1[i] = clampInt(input1[i], 0, 255)
	}
	return output0, output1
}

func rgbDeltaUnpack(input0, input1 int4) (output0, output1 int4) {
	output0, output1 = rgbaDeltaUnpack(input0, input1)
	output0[3] = 255
	output1[3] = 255
	return output0, output1
}

func rgbaUnpack(input0, input1 int4) (output0, output1 int4) {
	// Ported from rgba_unpack() in Source/astcenc_color_unquantize.cpp.
	if haddRGB(input0) > haddRGB(input1) {
		input0 = uncontractColor(input0)
		input1 = uncontractColor(input1)
		input0, input1 = input1, input0
	}
	return input0, input1
}

func rgbUnpack(input0, input1 int4) (output0, output1 int4) {
	output0, output1 = rgbaUnpack(input0, input1)
	output0[3] = 255
	output1[3] = 255
	return output0, output1
}

func rgbScaleAlphaUnpack(input0 int4, alpha1 uint8, scale uint8) (output0, output1 int4) {
	// Ported from rgb_scale_alpha_unpack() in Source/astcenc_color_unquantize.cpp.
	output1 = input0
	output1[3] = int(alpha1)

	for i := 0; i < 4; i++ {
		output0[i] = (input0[i] * int(scale)) >> 8
	}
	output0[3] = input0[3]
	return output0, output1
}

func rgbScaleUnpack(input0 int4, scale int) (output0, output1 int4) {
	// Ported from rgb_scale_unpack() in Source/astcenc_color_unquantize.cpp.
	output1 = input0
	output1[3] = 255

	for i := 0; i < 4; i++ {
		output0[i] = (input0[i] * scale) >> 8
	}
	output0[3] = 255
	return output0, output1
}

func luminanceUnpack(input []uint8) (output0, output1 int4) {
	lum0 := int(input[0])
	lum1 := int(input[1])
	output0 = int4{lum0, lum0, lum0, 255}
	output1 = int4{lum1, lum1, lum1, 255}
	return output0, output1
}

func luminanceDeltaUnpack(input []uint8) (output0, output1 int4) {
	v0 := int(input[0])
	v1 := int(input[1])
	l0 := (v0 >> 2) | (v1 & 0xC0)
	l1 := l0 + (v1 & 0x3F)
	if l1 > 255 {
		l1 = 255
	}
	output0 = int4{l0, l0, l0, 255}
	output1 = int4{l1, l1, l1, 255}
	return output0, output1
}

func luminanceAlphaUnpack(input []uint8) (output0, output1 int4) {
	lum0 := int(input[0])
	lum1 := int(input[1])
	alpha0 := int(input[2])
	alpha1 := int(input[3])
	output0 = int4{lum0, lum0, lum0, alpha0}
	output1 = int4{lum1, lum1, lum1, alpha1}
	return output0, output1
}

func luminanceAlphaDeltaUnpack(input []uint8) (output0, output1 int4) {
	lum0 := int(input[0])
	lum1 := int(input[1])
	alpha0 := int(input[2])
	alpha1 := int(input[3])

	lum0 |= (lum1 & 0x80) << 1
	alpha0 |= (alpha1 & 0x80) << 1
	lum1 &= 0x7F
	alpha1 &= 0x7F

	if (lum1 & 0x40) != 0 {
		lum1 -= 0x80
	}
	if (alpha1 & 0x40) != 0 {
		alpha1 -= 0x80
	}

	lum0 >>= 1
	lum1 >>= 1
	alpha0 >>= 1
	alpha1 >>= 1

	lum1 += lum0
	alpha1 += alpha0

	lum1 = clampInt(lum1, 0, 255)
	alpha1 = clampInt(alpha1, 0, 255)

	output0 = int4{lum0, lum0, lum0, alpha0}
	output1 = int4{lum1, lum1, lum1, alpha1}
	return output0, output1
}

func unpackColorEndpoints(srgb bool, format uint8, input []uint8) (output0, output1 int4, ok bool) {
	switch int(format) {
	case fmtLuminance:
		output0, output1 = luminanceUnpack(input[:2])
	case fmtLuminanceDelta:
		output0, output1 = luminanceDeltaUnpack(input[:2])
	case fmtLuminanceAlpha:
		output0, output1 = luminanceAlphaUnpack(input[:4])
	case fmtLuminanceAlphaDelta:
		output0, output1 = luminanceAlphaDeltaUnpack(input[:4])
	case fmtRGBScale:
		input0 := int4{int(input[0]), int(input[1]), int(input[2]), 0}
		output0, output1 = rgbScaleUnpack(input0, int(input[3]))
	case fmtRGBScaleAlpha:
		input0 := int4{int(input[0]), int(input[1]), int(input[2]), int(input[4])}
		output0, output1 = rgbScaleAlphaUnpack(input0, input[5], input[3])
	case fmtRGB:
		input0 := int4{int(input[0]), int(input[2]), int(input[4]), 0}
		input1 := int4{int(input[1]), int(input[3]), int(input[5]), 0}
		output0, output1 = rgbUnpack(input0, input1)
	case fmtRGBDelta:
		input0 := int4{int(input[0]), int(input[2]), int(input[4]), 0}
		input1 := int4{int(input[1]), int(input[3]), int(input[5]), 0}
		output0, output1 = rgbDeltaUnpack(input0, input1)
	case fmtRGBA:
		input0 := int4{int(input[0]), int(input[2]), int(input[4]), int(input[6])}
		input1 := int4{int(input[1]), int(input[3]), int(input[5]), int(input[7])}
		output0, output1 = rgbaUnpack(input0, input1)
	case fmtRGBADelta:
		input0 := int4{int(input[0]), int(input[2]), int(input[4]), int(input[6])}
		input1 := int4{int(input[1]), int(input[3]), int(input[5]), int(input[7])}
		output0, output1 = rgbaDeltaUnpack(input0, input1)
	default:
		return int4{}, int4{}, false // HDR endpoint mode.
	}
	for i := range output0 {
		if srgb {
			output0[i] = output0[i]<<8 | 0x80
			output1[i] = output1[i]<<8 | 0x80
		} else {
			output0[i] *= 257
			output1[i] *= 257
		}
	}
	return output0, output1, true
}
