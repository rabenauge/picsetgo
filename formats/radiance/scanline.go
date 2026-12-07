package radiance

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

const (
	flatScanline = 1 << iota
	oldRLE
	componentRLE
)

func canUseRLE(width int) bool { return width >= 8 && width <= 32767 }

// scanlines accepts a nil pixel slice to validate the raster without an
// image-sized allocation. File order is preserved for both kinds of RLE.
func scanlines(data []byte, h header, pixels []pixel) (remaining int, modes int, err error) {
	start, rowStep, pixelStep := h.rasterOrder()
	for row := range h.major.length {
		var mode int
		data, mode, err = readScanline(data, h.minor.length, pixels, start, pixelStep)
		if err != nil {
			return 0, 0, fmt.Errorf("radiance: scanline %d: %w", row, err)
		}
		modes |= mode
		start += rowStep
	}
	return len(data), modes, nil
}

func readScanline(data []byte, width int, pixels []pixel, start, step int) ([]byte, int, error) {
	if len(data) < 4 {
		return nil, 0, io.ErrUnexpectedEOF
	}
	if canUseRLE(width) && data[0] == 2 && data[1] == 2 && data[2]&0x80 == 0 {
		if int(binary.BigEndian.Uint16(data[2:4])) != width {
			return nil, 0, errors.New("component RLE width mismatch")
		}
		rest, err := readComponentRLE(data[4:], width, pixels, start, step)
		return rest, componentRLE, err
	}
	mode := flatScanline
	var previous pixel
	var shift uint
	for x := 0; x < width; {
		if len(data) < 4 {
			return nil, 0, io.ErrUnexpectedEOF
		}
		p := pixel(data[:4])
		data = data[4:]
		if p[0] == 1 && p[1] == 1 && p[2] == 1 {
			mode = oldRLE
			if x == 0 || shift >= 32 {
				return nil, 0, errors.New("invalid old RLE repeat")
			}
			n := uint64(p[3]) << shift
			if n > uint64(width-x) {
				return nil, 0, errors.New("old RLE repeat crosses scanline")
			}
			if pixels != nil {
				for i := range int(n) {
					pixels[start+(x+i)*step] = previous
				}
			}
			x += int(n)
			shift += 8
			continue
		}
		previous = p
		shift = 0
		if pixels != nil {
			pixels[start+x*step] = p
		}
		x++
	}
	return data, mode, nil
}

func readComponentRLE(data []byte, width int, pixels []pixel, start, step int) ([]byte, error) {
	for channel := range 4 {
		for x := 0; x < width; {
			if len(data) < 2 {
				return nil, io.ErrUnexpectedEOF
			}
			code := int(data[0])
			data = data[1:]
			count := code
			if code > 128 {
				count -= 128
			}
			if count == 0 || count > width-x {
				return nil, errors.New("invalid component RLE packet length")
			}
			if code > 128 {
				if pixels != nil {
					for i := range count {
						pixels[start+(x+i)*step][channel] = data[0]
					}
				}
				data = data[1:]
			} else {
				if len(data) < count {
					return nil, io.ErrUnexpectedEOF
				}
				if pixels != nil {
					for i, sample := range data[:count] {
						pixels[start+(x+i)*step][channel] = sample
					}
				}
				data = data[count:]
			}
			x += count
		}
	}
	return data, nil
}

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
