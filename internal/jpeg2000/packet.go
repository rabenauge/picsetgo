package jpeg2000

import "math/bits"

// Packet headers use only seven bits in the byte after 0xff.
type packetReader struct {
	data    []byte
	current byte
	left    int
	failed  bool
}

func (p *packetReader) bit() int {
	if p.left == 0 {
		if len(p.data) == 0 {
			p.failed = true
			return 0
		}
		p.left = 8
		if p.current == 255 {
			p.left = 7
			if p.data[0] >= 128 {
				p.failed = true
			}
		}
		p.current, p.data = p.data[0], p.data[1:]
	}
	p.left--
	return int(p.current>>p.left) & 1
}

// In a single layer each inclusion tag is queried at threshold one.
// For the zero bit-plane count we read up to the exact value instead.
// Cache value+1 so zero means that the node has yet to be visited.
func (p *packetReader) tag(tree []byte, x, y, w, h, limit int) int {
	i := y*w + x
	if tree[i] != 0 {
		return int(tree[i]) - 1
	}
	v := 0
	if w > 1 || h > 1 {
		v = p.tag(tree[w*h:], x/2, y/2, (w+1)/2, (h+1)/2, limit)
	}
	for v < limit && p.bit() == 0 {
		v++
	}
	tree[i] = byte(v + 1)
	return v
}

func (p *packetReader) read(n int) int {
	v := 0
	for range n {
		v = v<<1 | p.bit()
	}
	return v
}

func (p *packetReader) passes() int {
	if p.bit() == 0 {
		return 1
	}
	if p.bit() == 0 {
		return 2
	}
	if n := p.read(2); n != 3 {
		return 3 + n
	}
	if n := p.read(5); n != 31 {
		return 6 + n
	}
	return 37 + p.read(7)
}

type codeBlock struct {
	data                        []byte
	offset, length              int
	width, height, band, planes int
}

// Packet order is LL for resolution zero, then HL, LH and HH for each
// higher resolution. Each band has its own pair of tag trees.
func readPacket(blocks []codeBlock, data []byte, w, h, stride, base, res int, qcd []byte, keep bool) ([]codeBlock, []byte, bool) {
	p := packetReader{data: data}
	if p.bit() == 0 {
		return blocks, p.data, !p.failed
	}
	start := len(blocks)
	bodySize := 0
	lowW, lowH := (w+1)/2, (h+1)/2
	first, last := 1, 3
	if res == 0 {
		first, last = 0, 0
	}
	for band := first; band <= last; band++ {
		x, y, bw, bh, index := 0, 0, w, h, 0
		if band != 0 {
			index = 3*(res-1) + band
			bw, bh = lowW, lowH
			if band&1 != 0 {
				x, bw = lowW, w-lowW
			}
			if band&2 != 0 {
				y, bh = lowH, h-lowH
			}
		}
		magnitude := int(qcd[index]>>3) + 1
		nx, ny := (bw+63)/64, (bh+63)/64
		nodes := 1
		for a, b := nx, ny; a > 1 || b > 1; a, b = (a+1)/2, (b+1)/2 {
			nodes += a * b
		}
		trees := make([]byte, 2*nodes)
		for by := range ny {
			for bx := range nx {
				if p.tag(trees[:nodes], bx, by, nx, ny, 1) != 0 {
					continue
				}
				planes := magnitude - p.tag(trees[nodes:], bx, by, nx, ny, magnitude)
				passes := p.passes()
				if planes < 1 || passes != 3*planes-2 {
					return nil, nil, false
				}
				nbits := 3 + bits.Len(uint(passes)) - 1
				for p.bit() != 0 {
					nbits++
					if nbits > 16 {
						return nil, nil, false
					}
				}
				size := p.read(nbits)
				if p.failed || size == 0 {
					return nil, nil, false
				}
				if size > len(data)-bodySize {
					return nil, nil, false
				}
				bodySize += size
				if !keep {
					continue
				}
				blocks = append(blocks, codeBlock{
					offset: base + (y+64*by)*stride + x + 64*bx, length: size,
					width: min(64, bw-64*bx), height: min(64, bh-64*by), band: band, planes: planes,
				})
			}
		}
	}
	if p.current == 255 {
		p.left = 0
		p.bit()
	}
	if p.failed || bodySize > len(p.data) {
		return nil, nil, false
	}
	if !keep {
		return blocks, p.data[bodySize:], true
	}
	for i := start; i < len(blocks); i++ {
		n := blocks[i].length
		blocks[i].data, p.data = p.data[:n], p.data[n:]
	}
	return blocks, p.data, true
}
