// Copyright 2014 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package vp8l

import "encoding/binary"

// This file deals with image transforms, specified in section 3.

// nTiles returns the number of tiles needed to cover size pixels, where each
// tile's side is 1<<bits pixels long.
func nTiles(size int32, bits uint32) int32 {
	return (size + 1<<bits - 1) >> bits
}

const (
	transformTypePredictor     = 0
	transformTypeCrossColor    = 1
	transformTypeSubtractGreen = 2
	transformTypeColorIndexing = 3
	nTransformTypes            = 4
)

// transform holds the parameters for an invertible transform.
type transform struct {
	addGreen bool // Fuse an immediately following inverse subtract-green pass.
	// transformType is the type of the transform.
	transformType uint32
	// oldWidth is the width of the image before transformation (or
	// equivalently, after inverse transformation). The color-indexing
	// transform can reduce the width. For example, a 50-pixel-wide
	// image that only needs 4 bits (half a byte) per color index can
	// be transformed into a 25-pixel-wide image.
	oldWidth int32
	// bits is the log-2 size of the transform's tiles, for the predictor
	// and cross-color transforms. 8>>bits is the number of bits per
	// color index, for the color-index transform.
	bits uint32
	// pix is the tile values, for the predictor and cross-color
	// transforms, and the color palette, for the color-index transform.
	pix []byte
}

var inverseTransforms = [nTransformTypes]func(*transform, []byte, int32) []byte{
	transformTypePredictor:     inversePredictor,
	transformTypeCrossColor:    inverseCrossColor,
	transformTypeSubtractGreen: inverseSubtractGreen,
	transformTypeColorIndexing: inverseColorIndexing,
}

func inversePredictor(t *transform, pix []byte, h int32) []byte {
	if t.oldWidth == 0 || h == 0 {
		return pix
	}
	// The first pixel's predictor is mode 0 (opaque black).
	pix[3] += 0xff
	p := int32(4)
	for x := int32(1); x < t.oldWidth; x++ {
		// The rest of the first row's predictor is mode 1 (L).
		pix[p+0] += pix[p-4]
		pix[p+1] += pix[p-3]
		pix[p+2] += pix[p-2]
		pix[p+3] += pix[p-1]
		p += 4
	}
	predictRows(t, pix, 1, h)
	return pix
}

// pix starts with the reconstructed row immediately above start.
func predictRows(t *transform, pix []byte, start, h int32) {
	p, mask := 4*t.oldWidth, int32(1)<<t.bits-1
	top, tilesPerRow := 0, nTiles(t.oldWidth, t.bits)
	for y := start; y < h; y++ {
		// The first column's predictor is mode 2 (T).
		pix[p+0] += pix[top+0]
		pix[p+1] += pix[top+1]
		pix[p+2] += pix[top+2]
		pix[p+3] += pix[top+3]
		p, top = p+4, top+4

		q := 4 * (y >> t.bits) * tilesPerRow
		for x := int32(1); x < t.oldWidth; {
			mode := t.pix[q+1] & 15
			q += 4
			end := min(x|mask, t.oldWidth-1) + 1
			if mode == 1 || mode == 7 || (mode >= 11 && mode <= 13) {
				n := 4 * int(end-x)
				dst, prev := pix[p-4:int(p)+n], pix[top-4:top+n]
				switch mode {
				case 1:
					leftRun(dst)
				case 7:
					averageRun(dst, prev)
				case 11:
					selectRun(dst, prev)
				case 12:
					gradient(dst, prev)
				case 13:
					halfGradient(dst, prev)
				}
				x, p, top = end, p+int32(n), top+n
				continue
			}
			for ; x < end; x++ {
				switch mode {
				case 0: // Opaque black.
					pix[p+3] += 0xff

				case 2: // T.
					pix[p+0] += pix[top+0]
					pix[p+1] += pix[top+1]
					pix[p+2] += pix[top+2]
					pix[p+3] += pix[top+3]

				case 3: // TR.
					pix[p+0] += pix[top+4]
					pix[p+1] += pix[top+5]
					pix[p+2] += pix[top+6]
					pix[p+3] += pix[top+7]

				case 4: // TL.
					pix[p+0] += pix[top-4]
					pix[p+1] += pix[top-3]
					pix[p+2] += pix[top-2]
					pix[p+3] += pix[top-1]

				case 5: // Average2(Average2(L, TR), T).
					pix[p+0] += avg2(avg2(pix[p-4], pix[top+4]), pix[top+0])
					pix[p+1] += avg2(avg2(pix[p-3], pix[top+5]), pix[top+1])
					pix[p+2] += avg2(avg2(pix[p-2], pix[top+6]), pix[top+2])
					pix[p+3] += avg2(avg2(pix[p-1], pix[top+7]), pix[top+3])

				case 6: // Average2(L, TL).
					pix[p+0] += avg2(pix[p-4], pix[top-4])
					pix[p+1] += avg2(pix[p-3], pix[top-3])
					pix[p+2] += avg2(pix[p-2], pix[top-2])
					pix[p+3] += avg2(pix[p-1], pix[top-1])

				case 8: // Average2(TL, T).
					pix[p+0] += avg2(pix[top-4], pix[top+0])
					pix[p+1] += avg2(pix[top-3], pix[top+1])
					pix[p+2] += avg2(pix[top-2], pix[top+2])
					pix[p+3] += avg2(pix[top-1], pix[top+3])

				case 9: // Average2(T, TR).
					pix[p+0] += avg2(pix[top+0], pix[top+4])
					pix[p+1] += avg2(pix[top+1], pix[top+5])
					pix[p+2] += avg2(pix[top+2], pix[top+6])
					pix[p+3] += avg2(pix[top+3], pix[top+7])

				case 10: // Average2(Average2(L, TL), Average2(T, TR)).
					pix[p+0] += avg2(avg2(pix[p-4], pix[top-4]), avg2(pix[top+0], pix[top+4]))
					pix[p+1] += avg2(avg2(pix[p-3], pix[top-3]), avg2(pix[top+1], pix[top+5]))
					pix[p+2] += avg2(avg2(pix[p-2], pix[top-2]), avg2(pix[top+2], pix[top+6]))
					pix[p+3] += avg2(avg2(pix[p-1], pix[top-1]), avg2(pix[top+3], pix[top+7]))
				}
				p, top = p+4, top+4
			}
		}
	}
}

// Keep the left pixel in a register across each run. Mask the high bits
// before adding to prevent carries between channels, then restore them.
func addPixels(a, b uint32) uint32 {
	const lo = 0x7f7f7f7f
	return ((a & lo) + (b & lo)) ^ ((a ^ b) &^ lo)
}

func leftRun(dst []byte) {
	left := binary.LittleEndian.Uint32(dst)
	for i := 4; i+3 < len(dst); i += 4 {
		left = addPixels(left, binary.LittleEndian.Uint32(dst[i:]))
		binary.LittleEndian.PutUint32(dst[i:], left)
	}
}

func averageRun(dst, prev []byte) {
	left := binary.LittleEndian.Uint32(dst)
	for i := 4; i+3 < len(dst); i += 4 {
		top := binary.LittleEndian.Uint32(prev[i:])
		avg := (left & top) + (((left ^ top) & 0xfefefefe) >> 1)
		left = addPixels(avg, binary.LittleEndian.Uint32(dst[i:]))
		binary.LittleEndian.PutUint32(dst[i:], left)
	}
}

func pixelDistance(a, b uint32) int32 {
	return abs(int32(byte(a))-int32(byte(b))) +
		abs(int32(byte(a>>8))-int32(byte(b>>8))) +
		abs(int32(byte(a>>16))-int32(byte(b>>16))) +
		abs(int32(a>>24)-int32(b>>24))
}

func selectRun(dst, prev []byte) {
	left := binary.LittleEndian.Uint32(dst)
	corner := binary.LittleEndian.Uint32(prev)
	for i := 4; i+3 < len(dst); i += 4 {
		top := binary.LittleEndian.Uint32(prev[i:])
		// The spec chooses the upper pixel on ties.
		if pixelDistance(corner, top) >= pixelDistance(corner, left) {
			left = top
		}
		left = addPixels(left, binary.LittleEndian.Uint32(dst[i:]))
		binary.LittleEndian.PutUint32(dst[i:], left)
		corner = top
	}
}

func halfGradient(dst, prev []byte) {
	r, g, b, a := dst[0], dst[1], dst[2], dst[3]
	for i := 4; i+3 < len(dst); i += 4 {
		_ = prev[i+3]
		r = dst[i] + clampAddSubtractHalf(avg2(r, prev[i]), prev[i-4])
		g = dst[i+1] + clampAddSubtractHalf(avg2(g, prev[i+1]), prev[i-3])
		b = dst[i+2] + clampAddSubtractHalf(avg2(b, prev[i+2]), prev[i-2])
		a = dst[i+3] + clampAddSubtractHalf(avg2(a, prev[i+3]), prev[i-1])
		dst[i], dst[i+1], dst[i+2], dst[i+3] = r, g, b, a
	}
}

// Mode 12 predicts from the left, above and upper-left pixel.
// Keep the reconstructed left pixel in registers for the whole tile run.
func gradient(dst, prev []byte) {
	r, g, b, a := dst[0], dst[1], dst[2], dst[3]
	for i := 4; i+3 < len(dst); i += 4 {
		_ = prev[i+3]
		r = dst[i] + clampAddSubtractFull(r, prev[i], prev[i-4])
		g = dst[i+1] + clampAddSubtractFull(g, prev[i+1], prev[i-3])
		b = dst[i+2] + clampAddSubtractFull(b, prev[i+2], prev[i-2])
		a = dst[i+3] + clampAddSubtractFull(a, prev[i+3], prev[i-1])
		dst[i], dst[i+1], dst[i+2], dst[i+3] = r, g, b, a
	}
}

func inverseCrossColor(t *transform, pix []byte, h int32) []byte {
	var p int
	tile := int32(1) << t.bits
	stride := 4 * nTiles(t.oldWidth, t.bits)
	for y := int32(0); y < h; y++ {
		q := (y >> t.bits) * stride
		for x := int32(0); x < t.oldWidth; x += tile {
			rb, gb, gr := int32(int8(t.pix[q])), int32(int8(t.pix[q+1])), int32(int8(t.pix[q+2]))
			q += 4
			end := p + 4*int(min(tile, t.oldWidth-x))
			if rb|gb|gr == 0 && !t.addGreen {
				p = end
				continue
			}
			for ; p < end; p += 4 {
				_ = pix[p+2]
				g := int32(int8(pix[p+1]))
				r := pix[p] + byte((gr*g)>>5)
				b := pix[p+2] + byte((gb*g)>>5) + byte((rb*int32(int8(r)))>>5)
				if t.addGreen {
					r += byte(g)
					b += byte(g)
				}
				pix[p], pix[p+2] = r, b
			}
		}
	}
	return pix
}

func inverseSubtractGreen(t *transform, pix []byte, h int32) []byte {
	for p := 0; p < len(pix); p += 4 {
		green := pix[p+1]
		pix[p+0] += green
		pix[p+2] += green
	}
	return pix
}

func inverseColorIndexing(t *transform, pix []byte, h int32) []byte {
	if t.bits == 0 {
		for p := 0; p < len(pix); p += 4 {
			i := 4 * uint32(pix[p+1])
			pix[p+0] = t.pix[i+0]
			pix[p+1] = t.pix[i+1]
			pix[p+2] = t.pix[i+2]
			pix[p+3] = t.pix[i+3]
		}
		return pix
	}

	dst := make([]byte, 4*t.oldWidth*h)
	unpackColors(t, pix, dst, h)
	return dst
}

func unpackColors(t *transform, pix, dst []byte, h int32) {
	vMask, xMask, bitsPerPixel := uint32(0), int32(0), uint32(8>>t.bits)
	switch t.bits {
	case 1:
		vMask, xMask = 0x0f, 0x01
	case 2:
		vMask, xMask = 0x03, 0x03
	case 3:
		vMask, xMask = 0x01, 0x07
	}

	d, p, v := 0, 0, uint32(0)
	for y := int32(0); y < h; y++ {
		for x := int32(0); x < t.oldWidth; x++ {
			if x&xMask == 0 {
				v = uint32(pix[p+1])
				p += 4
			}

			i := 4 * (v & vMask)
			dst[d+0] = t.pix[i+0]
			dst[d+1] = t.pix[i+1]
			dst[d+2] = t.pix[i+2]
			dst[d+3] = t.pix[i+3]
			d += 4

			v >>= bitsPerPixel
		}
	}
}

func abs(x int32) int32 {
	return max(x, -x)
}

func avg2(a, b uint8) uint8 {
	return uint8((int32(a) + int32(b)) / 2)
}

func clampAddSubtractFull(a, b, c uint8) uint8 {
	x := int32(a) + int32(b) - int32(c)
	return uint8(max(0, min(255, x)))
}

func clampAddSubtractHalf(a, b uint8) uint8 {
	x := int32(a) + (int32(a)-int32(b))/2
	return uint8(max(0, min(255, x)))
}
