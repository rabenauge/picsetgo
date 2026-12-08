package pvrtc

import (
	"encoding/binary"
	"fmt"
)

// Format selects the block footprint and the addressing used by a container.
type Format uint8

const (
	V1_2BPP Format = iota + 1
	V1_4BPP
	V2_2BPP
	V2_4BPP
)

func (f Format) WordWidth() int {
	if f == V1_2BPP || f == V2_2BPP {
		return 8
	}
	return 4
}

func (f Format) BitsPerPixel() int { return 16 / f.WordWidth() }

func (f Format) IsV2() bool { return f == V2_2BPP || f == V2_4BPP }

func (f Format) String() string {
	version := 1
	if f.IsV2() {
		version = 2
	}
	return fmt.Sprintf("PVRTC%d %dbpp", version, f.BitsPerPixel())
}

func (f Format) ValidDimensions(w, h int) bool {
	if f.IsV2() {
		return w > 0 && h > 0
	}
	return ValidDimensions(w, h)
}

func (f Format) WordGrid(w, h int) (int, int) {
	width := f.WordWidth()
	if f.IsV2() {
		return (w + width - 1) / width, (h + 3) / 4
	}
	return wordGridV1(w, h, width)
}

func (f Format) Decode(data []byte, w, h int, opaque bool, put func(x, y int, pixel [4]byte)) {
	width := f.WordWidth()
	if !f.IsV2() {
		decodeV1(data, w, h, width, opaque, put)
		return
	}
	cols, rows := f.WordGrid(w, h)
	for y := 0; y < h; y += 4 {
		for x := 0; x < w; x += width {
			var n pvNeighborhood
			for j := range n {
				by := (y/4 + j - 1 + rows) % rows
				for i := range n[j] {
					bx := (x/width + i - 1 + cols) % cols
					n[j][i] = unpackV2(data[8*(by*cols+bx):])
				}
			}
			for dy := range min(4, h-y) {
				for dx := range min(width, w-x) {
					put(x+dx, y+dy, n.pixelV2(dx, dy, width))
				}
			}
		}
	}
}

func unpackV2(data []byte) pvWord {
	a, b := binary.LittleEndian.Uint16(data[4:]), binary.LittleEndian.Uint16(data[6:])
	// Both endpoints use B's opacity flag. Bit 15 of A is the hard flag.
	w := pvWord{mod: binary.LittleEndian.Uint32(data), mode: a&1 != 0, hard: a&0x8000 != 0}
	w.colors[0] = pvEndpoint(a&0x7fff|b&0x8000, true)
	w.colors[1] = pvEndpoint(b, false)
	if b&0x8000 == 0 {
		w.colors[1][3] |= 1
	}
	return w
}

func expandEndpoint(c [4]int) [4]byte {
	return [4]byte{byte(c[0]<<3 | c[0]>>2), byte(c[1]<<3 | c[1]>>2),
		byte(c[2]<<3 | c[2]>>2), byte(c[3] * 17)}
}

// The four modulation codes select endpoints from the surrounding words.
// Rows and columns start at the center of the top-left word (P), with Q
// to its right, R beneath it and S diagonally opposite. At (0,0) use the
// normal four-color blend of P instead. See Khronos Data Format, PVRTC2.
const (
	pa = iota
	pb
	qa
	qb
	ra
	rb
	sa
	sb
)

var localPalette = [4][4][4]byte{
	{{}, {pa, pb, qa, qb}, {pa, pb, qa, qb}, {pa, pb, qa, qb}},
	{{pa, pb, ra, rb}, {pa, pb, qa, rb}, {pa, pb, qa, qb}, {sa, pb, qa, qb}},
	{{pa, pb, ra, rb}, {pa, pb, ra, rb}, {pa, sb, ra, qb}, {sa, sb, qa, qb}},
	{{pa, pb, ra, rb}, {pa, sb, ra, rb}, {sa, sb, ra, rb}, {sa, sb, ra, qb}},
}

func (n *pvNeighborhood) pixelV2(x, y, width int) [4]byte {
	// H belongs to the top-left interpolation word, while the modulation
	// flag and texel code belong to the word that actually covers (x,y).
	px, py := x+width/2, y+2
	bx, by := px/width, py/4
	w := &n[1][1]
	code := w.mod >> (2 * (4*y + x)) & 3
	if !n[by][bx].hard {
		if width == 4 && w.mode && code == 2 {
			return [4]byte{}
		}
		return n.pixel(x, y, width, false)
	}
	var weight int
	if width == 4 && w.mode {
		fx, fy := px%4, py%4
		if fx != 0 || fy != 0 {
			index := localPalette[fy][fx][code]
			return expandEndpoint(n[by+int(index/4)][bx+int(index/2%2)].colors[index%2])
		}
		weight = pvWeights[code]
	} else {
		weight, _ = n.weight(x, y, width)
	}
	a, b := expandEndpoint(w.colors[0]), expandEndpoint(w.colors[1])
	for i := range a {
		a[i] = byte((int(a[i])*(8-weight) + int(b[i])*weight) / 8)
	}
	return a
}
