// Package pvrtc decodes PowerVR PVRTC1 and PVRTC2 surfaces.
package pvrtc

import (
	"encoding/binary"
)

// PVRTC1 stores two low-resolution color samples per word. Each texel blends
// two bilinearly interpolated colors using its own modulation weight.
// Reference: Khronos Data Format Specification, PVRTC1 2bpp and 4bpp.
type pvWord struct {
	colors [2][4]int // 5-bit RGB and 4-bit alpha, before interpolation
	mod    uint32
	mode   bool
	hard   bool
}

func pvEndpoint(c uint16, first bool) [4]int {
	// The low bit in the first endpoint selects the modulation mode.
	if first {
		c &^= 1
	}
	r, g, b := int(c>>10&31), int(c>>5&31), int(c&31)
	if c&0x8000 != 0 {
		if first {
			b |= b >> 4
		}
		return [4]int{r, g, b, 15}
	}
	r, g, b = int(c>>8&15), int(c>>4&15), int(c&15)
	r = r<<1 | r>>3
	g = g<<1 | g>>3
	if first {
		b = b<<1 | b>>2
	} else {
		b = b<<1 | b>>3
	}
	return [4]int{r, g, b, int(c>>12&7) * 2}
}

// MortonIndex returns the reflected Morton index for a power-of-two grid.
func MortonIndex(x, y, nx, ny int) int {
	index := 0
	shift := 0
	for mask := 1; mask < min(nx, ny); mask <<= 1 {
		index |= ((y & mask) | ((x & mask) << 1)) << shift
		shift++
	}
	return index | ((x|y)>>shift)<<(2*shift)
}

var pvWeights = [4]int{0, 3, 5, 8}

func (w *pvWord) storedWeight(x, y, width int) int {
	pos := y*width + x
	if width == 4 {
		return pvWeights[w.mod>>(2*pos)&3]
	}
	if !w.mode {
		return int(w.mod>>pos&1) * 8
	}
	shift := pos &^ 1 // two modulation bits per checkerboard pair
	code := w.mod >> shift & 3
	if shift == 0 || (shift == 20 && w.mod&1 != 0) {
		code = (code >> 1) * 3
	}
	return pvWeights[code]
}

type pvNeighborhood [3][3]pvWord

func (n *pvNeighborhood) weight(x, y, width int) (weight int, punch bool) {
	w := &n[1][1]
	if width == 4 && w.mode {
		code := w.mod >> (2 * (4*y + x)) & 3
		return [4]int{0, 4, 4, 8}[code], code == 2
	}
	if width == 4 || !w.mode || (x+y)&1 == 0 {
		return w.storedWeight(x, y, width), false
	}
	// Neighboring words may use different modulation encodings.
	sample := func(x, y int) int {
		px, py := x+width, y+4
		return n[py/4][px/width].storedWeight(px%width, py%4, width)
	}
	if w.mod&1 == 0 {
		return (sample(x-1, y) + sample(x+1, y) + sample(x, y-1) + sample(x, y+1) + 2) / 4, false
	}
	if w.mod&(1<<20) != 0 {
		return (sample(x, y-1) + sample(x, y+1) + 1) / 2, false
	}
	return (sample(x-1, y) + sample(x+1, y) + 1) / 2, false
}

func (n *pvNeighborhood) pixel(x, y, width int, opaque bool) [4]byte {
	px, py := x+width/2, y+2
	bx, by := px/width, py/4
	fx, fy := px%width, py%4
	factors := [4]int{(width - fx) * (4 - fy), fx * (4 - fy), (width - fx) * fy, fx * fy}
	corners := [4]*pvWord{&n[by][bx], &n[by][bx+1], &n[by+1][bx], &n[by+1][bx+1]}
	weight, punch := n.weight(x, y, width)
	var out [4]byte
	for ch := range out {
		var ends [2]int
		for side := range ends {
			sum := factors[0]*corners[0].colors[side][ch] + factors[1]*corners[1].colors[side][ch] +
				factors[2]*corners[2].colors[side][ch] + factors[3]*corners[3].colors[side][ch]
			if width == 8 {
				sum >>= 1
			}
			if ch == 3 {
				ends[side] = sum + (sum >> 4)
			} else {
				ends[side] = (sum >> 1) + (sum >> 6)
			}
		}
		out[ch] = byte((ends[0]*(8-weight) + ends[1]*weight) / 8)
	}
	if opaque {
		out[3] = 255
	} else if punch {
		out[3] = 0
	}
	return out
}

// ValidDimensions reports whether a surface can use PVRTC1 addressing.
func ValidDimensions(w, h int) bool {
	return w > 0 && h > 0 && w&(w-1) == 0 && h&(h-1) == 0
}

// wordGridV1 returns the stored grid of 8-byte words, including the minimum
// 2x2 footprint of small mipmaps. wordWidth is 8 for 2bpp and 4 for 4bpp.
func wordGridV1(w, h, wordWidth int) (int, int) {
	return max(2, w/wordWidth), max(2, h/4)
}

// decodeV1 emits texels in stored coordinates. Callers validate dimensions
// and supply the complete word grid, since interpolation wraps at its edges.
func decodeV1(data []byte, w, h, width int, opaque bool, put func(x, y int, pixel [4]byte)) {
	nx, ny := wordGridV1(w, h, width)
	for y := 0; y < h; y += 4 {
		for x := 0; x < w; x += width {
			var neighbors pvNeighborhood
			for j := range neighbors {
				for i := range neighbors[j] {
					bx, by := (x/width+i-1)&(nx-1), (y/4+j-1)&(ny-1)
					off := 8 * MortonIndex(bx, by, nx, ny)
					a, b := binary.LittleEndian.Uint16(data[off+4:]), binary.LittleEndian.Uint16(data[off+6:])
					neighbors[j][i] = pvWord{colors: [2][4]int{pvEndpoint(a, true), pvEndpoint(b, false)}, mod: binary.LittleEndian.Uint32(data[off:]), mode: a&1 != 0}
				}
			}
			for dy := range min(4, h-y) {
				for dx := range min(width, w-x) {
					p := neighbors.pixel(dx, dy, width, opaque)
					put(x+dx, y+dy, p)
				}
			}
		}
	}
}
