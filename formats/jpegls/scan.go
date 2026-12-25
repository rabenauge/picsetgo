package jpegls

import (
	"errors"
	"io"
	"math/bits"

	"github.com/rabenauge/picsetgo/internal/jlsfile"
)

var errCode = errors.New("jpegls: invalid entropy code")

// In JPEG-LS only one bit is stuffed after FF. A set high bit in the
// next byte identifies a marker, which belongs to the segment parser.
type entropy struct {
	data []byte
	left int
	last byte
	err  error
}

func (r *entropy) read(n int) int {
	v := 0
	for n > 0 {
		if r.left == 0 {
			if len(r.data) == 0 || r.data[0] == 255 && (len(r.data) < 2 || r.data[1] >= 128) {
				r.err = io.ErrUnexpectedEOF
				return 0
			}
			r.left = 8
			if r.last == 255 {
				r.left = 7
			}
			r.last, r.data = r.data[0], r.data[1:]
		}
		k := min(n, r.left)
		r.left -= k
		v = v<<k | int(r.last>>r.left)&(1<<k-1)
		n -= k
	}
	return v
}

func (r *entropy) finish() error {
	if r.err != nil {
		return r.err
	}
	if r.read(r.left) != 0 {
		return errCode
	}
	if r.last == 255 && r.read(7) != 0 {
		return errCode
	}
	return r.err
}

// T.87 Annex A. The 365 regular contexts share statistics between
// components in an interleaved scan. The final two are run interruptions.
type context struct {
	sum, count, bias, correction int
}

type scan struct {
	entropy
	contexts                     [367]context
	threshold                    [3]int
	near, maximum, step          int
	modulus, limit, qbits, reset int
}

func newScan(s *jlsfile.Stream, b []byte) *scan {
	m, n := s.MaxVal, s.Near
	precision := max(2, bits.Len(uint(m)))
	d := &scan{entropy: entropy{data: b}, near: n, maximum: m, step: 2*n + 1, reset: s.Reset, limit: 2 * (precision + max(8, precision))}
	d.modulus = (m+2*n)/d.step + 1
	d.qbits = bits.Len(uint(d.modulus - 1))
	for i := range d.contexts {
		d.contexts[i] = context{sum: max(2, (d.modulus+32)/64), count: 1}
	}
	// Default gradient thresholds from C.2.4.1.1, with LSE overrides.
	low := n + 1
	for i, base := range [3]int{3, 7, 21} {
		t := s.Thresholds[i]
		if t == 0 {
			shift := i + 2
			if m >= 128 {
				t = (min(m, 4095)+128)/256*(base-shift) + shift + (2*i+3)*n
			} else {
				t = max(shift, base/(256/(m+1))+(2*i+3)*n)
			}
			if t < low || t > m {
				t = low
			}
		}
		d.threshold[i], low = t, t
	}
	return d
}

func abs(v int) int { return max(v, -v) }

func (d *scan) quantize(delta int) int {
	v := abs(delta)
	q := 0
	switch {
	case v >= d.threshold[2]:
		q = 4
	case v >= d.threshold[1]:
		q = 3
	case v >= d.threshold[0]:
		q = 2
	case v > d.near:
		q = 1
	}
	if delta < 0 {
		return -q
	}
	return q
}

func (d *scan) golomb(c *context, runType, limit int) (int, int) {
	// k is the smallest integer for which N*2^k reaches the adjusted sum.
	k := bits.Len(uint((c.sum + runType*(c.count/2) - 1) / c.count))
	escape := limit - d.qbits - 1
	for zeros := 0; zeros <= escape; zeros++ {
		if d.read(1) != 0 {
			if zeros == escape {
				return d.read(d.qbits) + 1, k
			}
			return zeros<<k | d.read(k), k
		}
		if d.err != nil {
			return 0, k
		}
	}
	d.err = errCode
	return 0, k
}

func (d *scan) reconstruct(predictor, delta int) int {
	if abs(delta) > d.modulus/2 {
		d.err = errCode
		return 0
	}
	v := predictor + delta*d.step
	if v < -d.near {
		v += d.modulus * d.step
	} else if v > d.maximum+d.near {
		v -= d.modulus * d.step
	}
	return min(d.maximum, max(0, v))
}

func (c *context) update(amount, bias, reset int) {
	c.sum += amount
	c.bias += bias
	if c.count == reset {
		c.sum >>= 1
		c.count >>= 1
		c.bias >>= 1
	}
	c.count++
}

func (d *scan) regular(q, left, above, diagonal int) int {
	c := &d.contexts[abs(q)]
	sign := 1
	if q < 0 {
		sign = -1
	}
	// Median edge predictor, then apply the adaptive bias correction.
	p := min(max(left, above), max(min(left, above), left+above-diagonal))
	p = min(d.maximum, max(0, p+sign*c.correction))
	v, k := d.golomb(c, 0, d.limit)
	e := v >> 1
	if v&1 != 0 {
		e = ^e
	}
	if d.near == 0 && k == 0 && c.bias*2 <= -c.count {
		e = ^e
	}
	c.update(abs(e), e*d.step, d.reset)
	if c.bias <= -c.count {
		c.bias = max(1-c.count, c.bias+c.count)
		c.correction = max(-128, c.correction-1)
	} else if c.bias > 0 {
		c.bias = min(0, c.bias-c.count)
		c.correction = min(127, c.correction+1)
	}
	return d.reconstruct(p, sign*e)
}

// Run length exponents from Table A.2.
var exponent = [32]int{0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 9, 10, 11, 12, 13, 14, 15}

func (d *scan) run(index *int, remaining int) int {
	count := 0
	for d.read(1) == 1 {
		size := 1 << exponent[*index]
		if size > remaining-count {
			return remaining
		}
		*index = min(31, *index+1)
		count += size
		if count == remaining {
			return count
		}
	}
	count += d.read(exponent[*index])
	if count >= remaining {
		d.err = errCode
		return 0
	}
	return count
}

func (d *scan) interrupt(index, left, above int, sample bool) int {
	typ, p, sign := 0, above, 1
	if !sample && abs(left-above) <= d.near {
		typ, p = 1, left
	} else if left > above {
		sign = -1
	}
	// Here bias counts negative residuals instead of accumulating their sum.
	c := &d.contexts[365+typ]
	v, k := d.golomb(c, typ, d.limit-1-exponent[index])
	v += typ
	e := (v + 1) / 2
	negative := 0
	if e != 0 && (v&1 != 0) != (k == 0 && 2*c.bias < c.count) {
		e = -e
		negative = 1
	}
	c.update((v+1)/2-typ, negative, d.reset)
	return d.reconstruct(p, sign*e)
}

type line struct {
	above, current []int
	runIndex       int
}

func (d *scan) row(lines []line, w int) error {
	for i := range lines {
		l := &lines[i]
		l.current[0] = l.above[1]
		l.above[w+1] = l.above[w]
	}
	// Sample interleave enters run mode only if every gradient of
	// every component is flat. Planar and line scans pass a single line.
	var q [3]int
	for x := 1; x <= w; {
		flat := true
		for i, l := range lines {
			a := l.above
			q[i] = 81*d.quantize(a[x+1]-a[x]) + 9*d.quantize(a[x]-a[x-1]) + d.quantize(a[x-1]-l.current[x-1])
			flat = flat && q[i] == 0
		}
		if flat {
			idx := &lines[0].runIndex
			length := d.run(idx, w-x+1)
			for _, l := range lines {
				left := l.current[x-1]
				for j := range length {
					l.current[x+j] = left
				}
				if x+length <= w {
					l.current[x+length] = d.interrupt(*idx, left, l.above[x+length], len(lines) > 1)
				}
			}
			if x+length <= w {
				*idx = max(0, *idx-1)
			}
			x += length
		} else {
			for i, l := range lines {
				l.current[x] = d.regular(q[i], l.current[x-1], l.above[x], l.above[x-1])
			}
		}
		if d.err != nil {
			return d.err
		}
		x++
	}
	return nil
}
