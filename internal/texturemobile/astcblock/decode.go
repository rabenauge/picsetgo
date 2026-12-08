// Package astcblock decodes 2D ASTC LDR blocks into unassociated RGBA8.
package astcblock

import "errors"

var (
	errInvalid = errors.New("invalid ASTC block")
	errHDR     = errors.New("unsupported ASTC HDR block in LDR texture")
)

// Decode writes the visible rectangle of one block directly into the destination.
// bw and bh are the encoded footprint, w and h are its visible dimensions.
func Decode(src []byte, bw, bh int, srgb bool, dst []byte, stride, w, h int) error {
	b := physicalToSymbolic(src, bw, bh)
	switch b.blockType {
	case symBlockError:
		return errInvalid
	case symBlockConstF16:
		return errHDR
	case symBlockConstU16:
		c := [4]byte{byte(b.constantColor[0] >> 8), byte(b.constantColor[1] >> 8), byte(b.constantColor[2] >> 8), byte(b.constantColor[3] >> 8)}
		for y := range h {
			for x := range w {
				copy(dst[y*stride+4*x:], c[:])
			}
		}
		return nil
	}

	var left, right [blockMaxPartitions]int4
	for p := range int(b.partitionCount) {
		var ok bool
		left[p], right[p], ok = unpackColorEndpoints(srgb, b.colorFormats[p], b.colorValues[p][:])
		if !ok {
			return errHDR
		}
	}

	// ASTC maps texel coordinates to the weight grid in fixed point.
	// Use the full footprint for blocks cropped by the image boundary.
	xScale := (1024 + bw/2) / (bw - 1) * (b.xWeights - 1)
	yScale := (1024 + bh/2) / (bh - 1) * (b.yWeights - 1)
	for y := range h {
		gy := (y*yScale + 32) >> 6
		for x := range w {
			gx := (x*xScale + 32) >> 6
			primary := b.weight(gx, gy, 0)
			secondary := primary
			if b.plane2Component >= 0 {
				secondary = b.weight(gx, gy, weightsPlane2Offset)
			}
			var p uint8
			if b.partitionCount > 1 {
				p = selectPartition(int(b.partitionIndex), x, y, int(b.partitionCount), bw*bh < 32)
			}
			pix := dst[y*stride+4*x:][:4]
			for c := range pix {
				weight := primary
				if c == int(b.plane2Component) {
					weight = secondary
				}
				pix[c] = byte(((64-weight)*left[p][c] + weight*right[p][c] + 32) >> 14)
			}
		}
	}
	return nil
}

// weight uses the truncated bilinear filter specified by ASTC. Clamping the
// neighbors at the grid edges only affects indices with zero contribution.
func (b *symbolicBlock) weight(gx, gy, plane int) int {
	x, y := gx>>4, gy>>4
	xf, yf := gx&15, gy&15
	c11 := (xf*yf + 8) >> 4
	c10, c01 := xf-c11, yf-c11
	c00 := 16 - c10 - c01 - c11
	i0 := plane + y*b.xWeights
	i1 := plane + min(y+1, b.yWeights-1)*b.xWeights
	x1 := min(x+1, b.xWeights-1)
	return (8 + c00*int(b.weights[i0+x]) + c10*int(b.weights[i0+x1]) + c01*int(b.weights[i1+x]) + c11*int(b.weights[i1+x1])) >> 4
}
