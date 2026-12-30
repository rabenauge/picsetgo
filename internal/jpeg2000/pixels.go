package jpeg2000

import (
	"encoding/binary"
	"image"

	codec "github.com/mrjoshuak/go-jpeg2000"
)

func render(raw *codec.FloatImage, depth int, associated, ycbcr bool) image.Image {
	b := raw.Bounds()
	p := raw.Components
	maximum := uint32(1)<<depth - 1
	sample := func(c, i int) uint16 {
		v := uint32(max(float32(0), min(p[c][i], float32(maximum))))
		switch maximum {
		case 255:
			return uint16(v * 257)
		case 65535:
			return uint16(v)
		default:
			return uint16((v*65535 + maximum/2) / maximum)
		}
	}
	if len(p) == 1 {
		if depth <= 8 {
			out := image.NewGray(b)
			for i := range out.Pix {
				out.Pix[i] = uint8(sample(0, i) >> 8)
			}
			return out
		}
		out := image.NewGray16(b)
		for i := range min(len(p[0]), b.Dx()*b.Dy()) {
			binary.BigEndian.PutUint16(out.Pix[2*i:], sample(0, i))
		}
		return out
	}
	var out image.Image
	var pix []byte
	if depth <= 8 {
		dst := image.NewNRGBA(b)
		out, pix = dst, dst.Pix
	} else {
		dst := image.NewNRGBA64(b)
		out, pix = dst, dst.Pix
	}
	for i := range min(len(p[0]), b.Dx()*b.Dy()) {
		r := sample(0, i)
		g, blue, a := r, r, uint16(65535)
		if len(p) >= 3 {
			g, blue = sample(1, i), sample(2, i)
		}
		if ycbcr {
			// sYCC chroma is centred on the exact unsigned midpoint at source precision.
			midpoint := float64(uint32(1) << (depth - 1))
			y := float64(p[0][i])
			cb, cr := float64(p[1][i])-midpoint, float64(p[2][i])-midpoint
			scale := func(v float64) uint16 { return uint16(max(0., min(65535., v*65535/float64(maximum))) + 0.5) }
			r, g, blue = scale(y+1.402*cr), scale(y-0.344136*cb-0.714136*cr), scale(y+1.772*cb)
		}
		if len(p) == 2 || len(p) == 4 {
			a = sample(len(p)-1, i)
		}
		if associated && a != 65535 {
			if a == 0 {
				r, g, blue = 0, 0, 0
			} else {
				// Match color.NRGBA64Model's full-precision unassociation.
				r = uint16(uint32(r) * 65535 / uint32(a))
				g = uint16(uint32(g) * 65535 / uint32(a))
				blue = uint16(uint32(blue) * 65535 / uint32(a))
			}
		}
		if depth <= 8 {
			q := pix[i*4:][:4]
			q[0], q[1], q[2], q[3] = byte(r>>8), byte(g>>8), byte(blue>>8), byte(a>>8)
		} else {
			q := pix[i*8:][:8]
			binary.BigEndian.PutUint16(q, r)
			binary.BigEndian.PutUint16(q[2:], g)
			binary.BigEndian.PutUint16(q[4:], blue)
			binary.BigEndian.PutUint16(q[6:], a)
		}
	}
	return out
}

// roundSamples restores PicSetGo's nearest-integer scaling in place.
// The codec truncates s*65535/maxSample. With 9–15 input bits the
// expansion is injective, so rounding up the inverse recovers s exactly.
func roundSamples(pix []byte, depth int) {
	maxSample := uint32(1)<<depth - 1
	for len(pix) >= 2 {
		v := uint32(binary.BigEndian.Uint16(pix))
		s := (v*maxSample + 65534) / 65535
		binary.BigEndian.PutUint16(pix, uint16((s*65535+maxSample/2)/maxSample))
		pix = pix[2:]
	}
}

// For sub-byte samples the codec truncates to 8 bits. Recover the sample
// through the injective mapping and match render's rounded 16-bit scaling.
func expandLowDepth(pix []byte, depth int) {
	maxSample := (1 << depth) - 1
	var table [256]byte
	for i := 0; i <= maxSample; i++ {
		table[i*255/maxSample] = byte(((i*65535 + maxSample/2) / maxSample) >> 8)
	}
	for i, v := range pix {
		pix[i] = table[v]
	}
}

// Convert associated RGBA in place with the same 16-bit arithmetic as
// render. Eight-bit input must be expanded before unassociation.
func straighten(pix []byte, step int) {
	for len(pix) >= 4*step {
		p := pix[:4*step]
		pix = pix[4*step:]
		if step == 1 {
			a := uint32(p[3])
			if a == 255 {
				continue
			}
			for i := range 3 {
				if a == 0 {
					p[i] = 0
				} else {
					p[i] = byte((uint32(p[i]) * 65535 / a) >> 8)
				}
			}
		} else {
			a := uint32(binary.BigEndian.Uint16(p[6:]))
			if a == 65535 {
				continue
			}
			for i := 0; i < 6; i += 2 {
				v := uint32(0)
				if a != 0 {
					v = uint32(binary.BigEndian.Uint16(p[i:])) * 65535 / a
				}
				binary.BigEndian.PutUint16(p[i:], uint16(v))
			}
		}
	}
}
