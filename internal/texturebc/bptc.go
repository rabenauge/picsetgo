package texturebc

import (
	"encoding/binary"
	"math"
)

// BC6H mode 11 and BC7 mode 6 both spend the final 63 bits on
// interpolation indices. The first index has an implicit zero high bit.
var weights4 = [...]int{0, 4, 9, 13, 17, 21, 26, 30, 34, 38, 43, 47, 51, 55, 60, 64}

func writeIndices(dst []byte, low, bit64 uint64, indices [16]byte) {
	high := bit64
	for i, v := range indices {
		high |= uint64(v) << max(1, 4*i)
	}
	binary.LittleEndian.PutUint64(dst, low)
	binary.LittleEndian.PutUint64(dst[8:], high)
}

func anchor(indices *[16]byte, mask byte) bool {
	if indices[0] <= mask/2 {
		return false
	}
	for i := range indices {
		indices[i] = mask - indices[i]
	}
	return true
}

func encodeBC7(dst []byte, p *[16][4]byte) {
	a, b := endpoints(p, 4, false)
	best := 1 << 30
	for pass := 0; pass < 3; pass++ {
		// Each endpoint has a shared low bit. Use alpha's bit to preserve
		// fully opaque and fully transparent endpoints exactly.
		for j := range 3 {
			a[j] = a[j]&254 | a[3]&1
			b[j] = b[j]&254 | b[3]&1
		}
		var palette [16][4]byte
		for i, w := range weights4 {
			for j := range 4 {
				palette[i][j] = byte(((64-w)*int(a[j]) + w*int(b[j]) + 32) >> 6)
			}
		}
		var indices [16]byte
		var fit lineFit
		score := 0
		for i, c := range p {
			err := 1 << 30
			for j, v := range palette {
				if e := distance(c, v, 4); e < err {
					err, indices[i] = e, byte(j)
				}
			}
			score += err
			fit.add(c, weights4[indices[i]], 64)
		}
		if score >= best {
			break
		}
		best = score
		u, v := a, b
		if anchor(&indices, 15) {
			u, v = v, u
		}
		low := uint64(1 << 6)
		for j := range 4 {
			low |= uint64(u[j]>>1)<<(7+14*j) | uint64(v[j]>>1)<<(14+14*j)
		}
		writeIndices(dst, low|uint64(u[3]&1)<<63, uint64(v[3]&1), indices)
		if best == 0 || !fit.solve(&a, &b) {
			break
		}
	}
	// Mode 5 has independently indexed alpha, which is often preferable
	// when the color and opacity gradients run in different directions.
	if best > 64 {
		tryMode5(dst, p, best)
	}
}

func tryMode5(dst []byte, p *[16][4]byte, best int) {
	a, b := endpoints(p, 3, false)
	for j := range 3 {
		a[j] = a[j]&254 | a[j]>>7
		b[j] = b[j]&254 | b[j]>>7
	}
	for _, c := range p {
		a[3] = min(a[3], c[3])
		b[3] = max(b[3], c[3])
	}
	var pal [4][4]byte
	for i, w := range [...]int{0, 21, 43, 64} {
		for j := range 4 {
			pal[i][j] = byte(((64-w)*int(a[j]) + w*int(b[j]) + 32) >> 6)
		}
	}
	var rgb, alpha [16]byte
	for i, c := range p {
		rgbErr, aErr := 1<<30, 1<<30
		for j, v := range pal {
			if d := distance(c, v, 3); d < rgbErr {
				rgbErr, rgb[i] = d, byte(j)
			}
			d := int(c[3]) - int(v[3])
			if d*d < aErr {
				aErr, alpha[i] = d*d, byte(j)
			}
		}
		best -= rgbErr + aErr
		if best <= 0 {
			return
		}
	}
	if anchor(&rgb, 3) {
		for j := range 3 {
			a[j], b[j] = b[j], a[j]
		}
	}
	if anchor(&alpha, 3) {
		a[3], b[3] = b[3], a[3]
	}
	low := uint64(1 << 5)
	for j := range 3 {
		low |= uint64(a[j]>>1)<<(8+14*j) | uint64(b[j]>>1)<<(15+14*j)
	}
	low |= uint64(a[3])<<50 | uint64(b[3])<<58
	high := uint64(b[3] >> 6)
	for i := range 16 {
		high |= uint64(rgb[i])<<max(2, 1+2*i) | uint64(alpha[i])<<max(33, 32+2*i)
	}
	binary.LittleEndian.PutUint64(dst, low)
	binary.LittleEndian.PutUint64(dst[8:], high)
}

// halfMagnitude maps positive binary32 samples to the finite binary16
// codes interpolated by BC6H. Keep the sign separate for signed blocks.
func halfMagnitude(v float32) int {
	switch {
	case !(v > 0):
		return 0
	case v >= 65504:
		return 0x7bff
	case v < 0x1p-14:
		return int(v*0x1p24 + 0.5)
	default:
		return int((math.Float32bits(v) - 112<<23 + 0x1000) >> 13)
	}
}

// EncodeBC6H uses mode 11 with two independent 10-bit RGB endpoints.
func EncodeBC6H(dst []byte, src *[16][3]float32, signed bool) {
	var p [16][3]int
	for i, c := range src {
		for j, v := range c {
			if signed && v < 0 {
				p[i][j] = -halfMagnitude(-v)
			} else {
				p[i][j] = halfMagnitude(v)
			}
		}
	}
	dist := func(a, b [3]int) int64 {
		var sum int64
		for j := range 3 {
			d := int64(a[j] - b[j])
			sum += d * d
		}
		return sum
	}
	var a, b [3]int
	var farthest int64 = -1
	for i, c := range p {
		for _, d := range p[i:] {
			if e := dist(c, d); e > farthest {
				a, b, farthest = c, d, e
			}
		}
	}
	step, limit := 31, 1023
	if signed {
		step, limit = 62, 511
	}
	quant := func(v int) int {
		if v < 0 {
			return -min(limit, -v/step)
		}
		return min(limit, v/step)
	}
	for j := range 3 {
		a[j] = quant(a[j])
		b[j] = quant(b[j])
	}
	// Evaluate the actual interpolation weights in signed half-code space.
	var palette [16][3]int
	expand := func(q int) int {
		if q == 0 {
			return 0
		}
		sign := 1
		if q < 0 {
			sign, q = -1, -q
		}
		if q == limit {
			return sign * (limit*64 + 63)
		}
		return sign * (q*64 + 32)
	}
	for i, w := range weights4 {
		for j := range 3 {
			z := (expand(a[j])*(64-w) + expand(b[j])*w + 32) >> 6
			palette[i][j] = z * step / 64
		}
	}
	var indices [16]byte
	for i, c := range p {
		best := int64(math.MaxInt64)
		for j, v := range palette {
			if e := dist(c, v); e < best {
				best, indices[i] = e, byte(j)
			}
		}
	}
	if anchor(&indices, 15) {
		a, b = b, a
	}
	low := uint64(3)
	for j := range 3 {
		low |= uint64(a[j]&1023)<<(5+10*j) | uint64(b[j]&1023)<<(35+10*j)
	}
	writeIndices(dst, low, uint64(b[2]>>9&1), indices)
}
