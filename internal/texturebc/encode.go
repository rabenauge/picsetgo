package texturebc

import "encoding/binary"

// EncodeRGBA compresses a row-major 4x4 block of straight RGBA8 samples.
// The caller supplies the same format key as RGBADecoder.
func EncodeRGBA(dst []byte, format string, p *[16][4]byte) {
	switch format {
	case "DXT1":
		punch := false
		for _, c := range p {
			punch = punch || c[3] < 128
		}
		encodeColor(dst, p, punch)
	case "DXT3":
		var a uint64
		for i, c := range p {
			a |= uint64((int(c[3])+8)/17) << (4 * i)
		}
		binary.LittleEndian.PutUint64(dst, a)
		encodeColor(dst[8:], p, false)
	case "DXT5":
		encodeChannel(dst, p, 3)
		encodeColor(dst[8:], p, false)
	case "BC4_UNORM", "BC5_UNORM":
		encodeChannel(dst, p, 0)
		if format == "BC5_UNORM" {
			encodeChannel(dst[8:], p, 1)
		}
	case "BC7":
		encodeBC7(dst, p)
	default:
		panic("unsupported BC encoder: " + format)
	}
}

func encodeChannel(dst []byte, p *[16][4]byte, ch int) {
	lo, hi := byte(255), byte(0)
	for _, c := range p {
		lo = min(lo, c[ch])
		hi = max(hi, c[ch])
	}
	pal := dxt5AlphaPalette(hi, lo)
	value := uint64(hi) | uint64(lo)<<8
	for i, c := range p {
		best, index := 1<<16, 0
		for j, v := range pal {
			d := int(c[ch]) - int(v)
			if d*d < best {
				best, index = d*d, j
			}
		}
		value |= uint64(index) << (16 + 3*i)
	}
	binary.LittleEndian.PutUint64(dst, value)
}

func distance(a, b [4]byte, channels int) int {
	sum := 0
	for i := range channels {
		d := int(a[i]) - int(b[i])
		sum += d * d
	}
	return sum
}

// Start with the most distant pair of samples. Ignore transparent texels
// in BC1's three-color mode, where index 3 always means transparent black.
func endpoints(p *[16][4]byte, channels int, punch bool) (a, b [4]byte) {
	best := -1
	for i, x := range p {
		if punch && x[3] < 128 {
			continue
		}
		for _, y := range p[i:] {
			if punch && y[3] < 128 {
				continue
			}
			if d := distance(x, y, channels); d > best {
				a, b, best = x, y, d
			}
		}
	}
	return
}

func rgb565(c [4]byte) uint16 {
	q := func(v byte, n int) uint16 { return uint16((int(v)*n + 127) / 255) }
	return q(c[0], 31)<<11 | q(c[1], 63)<<5 | q(c[2], 31)
}

func encodeColor(dst []byte, p *[16][4]byte, punch bool) {
	a, b := endpoints(p, 3, punch)
	// Refine the endpoints by fitting the current palette assignments to
	// the source samples. Keep the best result after RGB565 quantization.
	best := 1 << 30
	for pass := 0; pass < 3; pass++ {
		u, v := rgb565(a), rgb565(b)
		if (u > v) == punch {
			u, v = v, u
		}
		if !punch && u == v {
			if u < 65535 {
				u++
			} else {
				v--
			}
		}
		word := uint64(u) | uint64(v)<<16
		pal := dxtPalette(u, v, false)
		weights := [4]int{0, 3, 1, 2}
		count := 4
		if punch {
			weights = [4]int{0, 2, 1}
			count = 3
		}
		var fit lineFit
		errSum := 0
		for i, c := range p {
			idx := 3
			if !punch || c[3] >= 128 {
				d := 1 << 30
				for j := range count {
					if e := distance(c, pal[j], 3); e < d {
						d, idx = e, j
					}
				}
				errSum += d
				fit.add(c, weights[idx], count-1)
			}
			word |= uint64(idx) << (32 + 2*i)
		}
		if errSum >= best {
			break
		}
		best = errSum
		binary.LittleEndian.PutUint64(dst, word)
		if best == 0 || !fit.solve(&a, &b) {
			break
		}
	}
}

// Normal equations for the least-squares line through indexed samples.
type lineFit struct {
	aa, ab, bb int
	a, b       [4]int
}

func (f *lineFit) add(c [4]byte, w, scale int) {
	u := scale - w
	f.aa += u * u
	f.ab += u * w
	f.bb += w * w
	for j, v := range c {
		f.a[j] += int(v) * u * scale
		f.b[j] += int(v) * w * scale
	}
}

func (f *lineFit) solve(a, b *[4]byte) bool {
	det := int64(f.aa)*int64(f.bb) - int64(f.ab)*int64(f.ab)
	if det == 0 {
		return false
	}
	quant := func(x, y, z, w int) byte {
		v := (int64(x)*int64(y) - int64(z)*int64(w) + det/2) / det
		return byte(min(255, max(0, v)))
	}
	for j := range 4 {
		a[j] = quant(f.a[j], f.bb, f.b[j], f.ab)
		b[j] = quant(f.b[j], f.aa, f.a[j], f.ab)
	}
	return true
}
