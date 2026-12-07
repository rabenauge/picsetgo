package jpegxr

// The coefficient positions and predictors in this file follow T.832 §9.5,
// §9.7 and the jxrlib strPredQuant and strPredQuantDec implementations.
// Copyright © Microsoft Corp. See LICENSE.jxrlib.

type predictor struct {
	coeff [maxComponents][16]int64
	index int
	cbp   [maxComponents]uint16
}

func absCoefficient(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// predictionDirection returns 0 for left, 1 for top and 2 for neither
// directional predictor (DC uses the mean when both neighbors exist).
func predictionDirection(horizontal, vertical int64) int {
	if horizontal*4 < vertical {
		return 1
	}
	if vertical*4 < horizontal {
		return 0
	}
	return 2
}

func predictLowpass(p *predictor, left, top, corner *predictor, format, channels int) int {
	mode := 3
	switch {
	case left == nil && top == nil:
	case left == nil:
		mode = 1
	case top == nil:
		mode = 0
	default:
		h := absCoefficient(corner.coeff[0][0] - left.coeff[0][0])
		v := absCoefficient(corner.coeff[0][0] - top.coeff[0][0])
		if format != yOnly {
			weight := int64(2)
			if format == yuv420 {
				weight = 8
			} else if format == yuv422 {
				weight = 4
			}
			h *= weight
			v *= weight
			for c := 1; c <= 2; c++ {
				h += absCoefficient(corner.coeff[c][0] - left.coeff[c][0])
				v += absCoefficient(corner.coeff[c][0] - top.coeff[c][0])
			}
		}
		mode = predictionDirection(h, v)
	}
	useLeft := mode == 0 && p.index == left.index
	useTop := mode == 1 && p.index == top.index
	for c := 0; c < channels; c++ {
		d := &p.coeff[c]
		subsampled := c > 0 && (format == yuv420 || format == yuv422)
		switch mode {
		case 0:
			d[0] += left.coeff[c][0]
		case 1:
			d[0] += top.coeff[c][0]
		case 2:
			sum := left.coeff[c][0] + top.coeff[c][0]
			if subsampled {
				sum++
			}
			d[0] += sum >> 1
		}

		switch {
		case subsampled && format == yuv420:
			if useLeft {
				d[1] += left.coeff[c][1]
			}
			if useTop {
				d[2] += top.coeff[c][2]
			}
		case subsampled && format == yuv422:
			if useLeft {
				d[1] += left.coeff[c][1]
				d[4] += left.coeff[c][4]
				d[5] += left.coeff[c][5]
			}
			if useTop {
				d[2] += top.coeff[c][6]
				d[4] += top.coeff[c][4]
			}
			if mode == 1 {
				d[6] += d[2]
			}
		default:
			if useLeft {
				for _, i := range [...]int{1, 2, 3} {
					d[i] += left.coeff[c][i]
				}
			}
			if useTop {
				for _, i := range [...]int{4, 8, 12} {
					d[i] += top.coeff[c][i]
				}
			}
		}
	}

	y := &p.coeff[0]
	h := absCoefficient(y[1]) + absCoefficient(y[2]) + absCoefficient(y[3])
	v := absCoefficient(y[4]) + absCoefficient(y[8]) + absCoefficient(y[12])
	for c := 1; c < min(channels, 3); c++ {
		d := &p.coeff[c]
		h += absCoefficient(d[1])
		switch format {
		case yuv420:
			v += absCoefficient(d[2])
		case yuv422:
			v += absCoefficient(d[2]) + absCoefficient(d[6])
			h += absCoefficient(d[5])
		default:
			v += absCoefficient(d[4])
		}
	}
	return 2 - predictionDirection(h, v)
}

func predictHighpass(block []int64, blocksWide, blocksHigh, orientation int) {
	// Blocks are stored in columns and predicted only within the macroblock.
	switch orientation {
	case 1:
		for x := 0; x < blocksWide; x++ {
			for y := 1; y < blocksHigh; y++ {
				base := (x*blocksHigh + y) * 16
				for _, k := range [...]int{2, 10, 9} {
					block[base+k] += block[base+k-16]
				}
			}
		}
	case 2:
		stride := blocksHigh * 16
		for base := stride; base < blocksWide*stride; base += 16 {
			for _, k := range [...]int{1, 5, 6} {
				block[base+k] += block[base+k-stride]
			}
		}
	}
}

var (
	lowpassPositions444 = [...]int{0, 128, 64, 208, 32, 240, 48, 224, 16, 192, 80, 144, 112, 176, 96, 160}
	lowpassPositions422 = [...]int{0, 64, 16, 80, 32, 96, 48, 112}
	lowpassPositions420 = [...]int{0, 32, 16, 48}
)

func channelBlocks(format, channel int) (wide, high int, lowpassPositions []int) {
	if channel > 0 {
		switch format {
		case yuv420:
			return 2, 2, lowpassPositions420[:]
		case yuv422:
			return 2, 4, lowpassPositions422[:]
		}
	}
	return 4, 4, lowpassPositions444[:]
}
