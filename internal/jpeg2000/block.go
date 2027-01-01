package jpeg2000

import "math/bits"

// A one-sample border lets a newly significant coefficient update all
// eight neighbors once. Store columns contiguously for the four-row scan.
// Bits 0..7 indicate significant W,E,N,S,NW,NE,SW,SE neighbors. Bits
// 8..11 indicate negative W,E,N,S neighbors.
const (
	pitch       = 66
	significant = 1 << 12
	visited     = 1 << 13
	refined     = 1 << 14
)

type blockDecoder struct {
	mqDecoder
	flags [pitch * pitch]uint16
}

// ISO/IEC 15444-1 Annex D. Index zero coding by the significance mask
// and sign coding by the four axial neighbors and their signs.
var zeroContext [4][256]byte
var signContext [256]struct{ context, prediction byte }

func init() {
	for i := range 256 {
		mask := byte(i)
		h, v, d := bits.OnesCount8(mask&3), bits.OnesCount8(mask&12), bits.OnesCount8(mask>>4)
		for band := range 4 {
			a, b := h, v
			if band == 1 {
				a, b = b, a
			}
			var ctx int
			switch {
			case band == 3:
				switch d {
				case 0, 1:
					ctx = 3*d + min(a+b, 2)
				case 2:
					ctx = 6 + min(a+b, 1)
				default:
					ctx = 8
				}
			case a == 0 && b == 0:
				ctx = min(d, 2)
			case a == 0:
				ctx = 2 + b
			case a == 1 && b == 0:
				ctx = 5 + min(d, 1)
			case a == 1:
				ctx = 7
			default:
				ctx = 8
			}
			zeroContext[band][i] = byte(ctx)
		}
		// Each negative neighbor contributes -1 instead of +1.
		h -= 2 * bits.OnesCount8(mask&(mask>>4)&3)
		v -= 2 * bits.OnesCount8(mask&(mask>>4)&12)
		if h < 0 || h == 0 && v < 0 {
			signContext[i].prediction = 1
			h, v = -h, -v
		}
		if h == 0 {
			signContext[i].context = byte(9 + min(v, 1))
		} else {
			signContext[i].context = byte(12 + min(1, max(-1, v)))
		}
	}
}

func (d *blockDecoder) sign(i int, bit int32) int32 {
	f := &d.flags
	s := signContext[(f[i]&15)|((f[i]>>4)&240)]
	neg := uint16(d.bit(s.context) ^ s.prediction)
	f[i] |= significant
	mark := 1 | neg<<8
	f[i+pitch] |= mark
	f[i-pitch] |= mark << 1
	f[i+1] |= mark << 2
	f[i-1] |= mark << 3
	f[i+pitch+1] |= 16
	f[i-pitch+1] |= 32
	f[i+pitch-1] |= 64
	f[i-pitch-1] |= 128
	if neg != 0 {
		return -bit
	}
	return bit
}

// The first bit-plane starts with cleanup. Subsequent planes propagate
// significance, refine existing magnitudes, then code unvisited samples.
// Accumulate signed coefficients directly in their final subband.
func (d *blockDecoder) decode(b codeBlock, out []int32, stride int) {
	clear(d.flags[:])
	d.start(b.data)
	for plane := b.planes - 1; plane >= 0; plane-- {
		bit := int32(1) << plane
		if plane < b.planes-1 {
			d.propagate(b, out, stride, bit)
			d.refine(b, out, stride, bit)
		}
		d.cleanup(b, out, stride, bit)
	}
}

func (d *blockDecoder) propagate(b codeBlock, out []int32, stride int, bit int32) {
	f, zc := &d.flags, &zeroContext[b.band]
	for y := 0; y < b.height; y += 4 {
		rows := min(4, b.height-y)
		for x := range b.width {
			start := (x+1)*pitch + y + 1
			for k := range rows {
				i := start + k
				if f[i]&significant == 0 && byte(f[i]) != 0 {
					f[i] |= visited
					if d.bit(zc[byte(f[i])]) != 0 {
						out[(y+k)*stride+x] = d.sign(i, bit)
					}
				}
			}
		}
	}
}

func (d *blockDecoder) refine(b codeBlock, out []int32, stride int, bit int32) {
	f := &d.flags
	for y := 0; y < b.height; y += 4 {
		rows := min(4, b.height-y)
		for x := range b.width {
			start := (x+1)*pitch + y + 1
			for k := range rows {
				i := start + k
				if f[i]&(significant|visited) != significant {
					continue
				}
				ctx := byte(14)
				if f[i]&refined != 0 {
					ctx = 16
				} else if byte(f[i]) != 0 {
					ctx = 15
				}
				if d.bit(ctx) != 0 {
					j := (y+k)*stride + x
					if out[j] < 0 {
						out[j] -= bit
					} else {
						out[j] += bit
					}
				}
				f[i] |= refined
			}
		}
	}
}

func (d *blockDecoder) cleanup(b codeBlock, out []int32, stride int, bit int32) {
	f, zc := &d.flags, &zeroContext[b.band]
	for y := 0; y < b.height; y += 4 {
		rows := min(4, b.height-y)
		for x := range b.width {
			start := (x+1)*pitch + y + 1
			k := 0
			if rows == 4 && f[start]|f[start+1]|f[start+2]|f[start+3] == 0 {
				if d.bit(17) == 0 {
					continue
				}
				k = int(d.bit(18)<<1 | d.bit(18))
				out[(y+k)*stride+x] = d.sign(start+k, bit)
				k++
			}
			for ; k < rows; k++ {
				i := start + k
				if f[i]&(visited|significant) == 0 && d.bit(zc[byte(f[i])]) != 0 {
					out[(y+k)*stride+x] = d.sign(i, bit)
				}
				f[i] &^= visited
			}
		}
	}
}
