package radiance

import (
	"errors"
	"math"
)

func appendComponentRLE(dst, channel []byte) []byte {
	for len(channel) > 0 {
		n := runLength(channel)
		if n >= 4 {
			dst = append(dst, byte(128+n), channel[0])
			channel = channel[n:]
			continue
		}
		// Include adjacent short runs in one literal packet.
		for n < min(len(channel), 128) {
			run := runLength(channel[n:])
			if run >= 4 {
				break
			}
			n = min(n+run, 128)
		}
		dst = append(dst, byte(n))
		dst = append(dst, channel[:n]...)
		channel = channel[n:]
	}
	return dst
}

func runLength(channel []byte) int {
	n := 1
	for n < min(len(channel), 127) && channel[n] == channel[0] {
		n++
	}
	return n
}

func packPixel(samples [3]float64) (pixel, error) {
	for i, value := range samples {
		if !finite(value) {
			return pixel{}, errors.New("non-finite color value")
		}
		samples[i] = max(0, value)
	}
	maximum := max(samples[0], samples[1], samples[2])
	_, exponent := math.Frexp(maximum)
	if maximum == 0 || exponent < -127 {
		return pixel{}, nil
	}
	if exponent > 127 {
		return pixel{}, errors.New("color exceeds Radiance exponent range")
	}
	var p pixel
	p[3] = byte(exponent + 128)
	for i, sample := range samples {
		p[i] = byte(min(255, math.Ldexp(sample, 8-exponent)))
	}
	return p, nil
}
