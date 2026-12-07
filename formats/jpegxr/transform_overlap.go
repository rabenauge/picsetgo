package jpegxr

import "image"

// The overlap lifting operations are adapted from jxrlib
// (Copyright © Microsoft Corp.). See LICENSE.jxrlib.

type transformPlane struct {
	blocks     []int64
	mbWidth    int
	blocksWide int
	blocksHigh int
}

func (p transformPlane) filterTiles(tileX, tileY []int, samples, legacy bool, legacyHP []int64) {
	width, height := p.blocksWide, p.blocksHigh
	if samples {
		width, height = width*4, height*4
	}
	for j := 1; j < len(tileY); j++ {
		for i := 1; i < len(tileX); i++ {
			rect := image.Rect(tileX[i-1]*width, tileY[j-1]*height, tileX[i]*width, tileY[j]*height)
			if !samples && p.blocksWide == 2 {
				p.filterChromaDCLP(rect, legacy)
			} else {
				p.filter4(rect, width, height, samples, legacy, legacyHP)
			}
		}
	}
}

func (p transformPlane) filterPoint(x, y, width, height int, samples bool) *int64 {
	mb := (y/height*p.mbWidth + x/width) * (p.blocksWide * p.blocksHigh * 16)
	x, y = x%width, y%height
	if samples {
		return &p.blocks[mb+sampleIndex(p.blocksHigh, x, y)]
	}
	return &p.blocks[mb+blockDCIndex(p.blocksHigh, x, y)]
}

// The interior filters cover disjoint regions centered on block intersections.
// The edges use the same grid with one-dimensional filters in the remaining strips.
func (p transformPlane) filter4(rect image.Rectangle, width, height int, samples, legacy bool, legacyHP []int64) {
	left, right := rect.Min.X, rect.Max.X
	top, bottom := rect.Min.Y, rect.Max.Y
	for y := top + 2; y < bottom-2; y += 4 {
		for x := left + 2; x < right-2; x += 4 {
			var point [16]*int64
			for row := 0; row < 4; row++ {
				for col := 0; col < 4; col++ {
					point[row*4+col] = p.filterPoint(x+col, y+row, width, height, samples)
				}
			}
			overlap4x4(point, samples, legacy)
			if legacy && samples {
				var quant int64
				if len(legacyHP) != 0 {
					// The legacy decoder takes the factor from the macroblock
					// being decoded when its row buffers release these samples.
					offsetX, offsetY := 6, 6
					if p.blocksWide == 4 {
						offsetX, offsetY = 10, 10
					}
					mbX := min((x+offsetX)/width, p.mbWidth-1)
					mbY := (y + offsetY) / height
					index := min(mbY*p.mbWidth+mbX, len(legacyHP)-1)
					quant = legacyHP[index]
				}
				if len(legacyHP) == 0 || quant > 20 {
					compensateLegacyDC(point, quant, len(legacyHP) == 0)
				}
			}
		}
	}
	for y := top + 2; y < bottom-2; y += 4 {
		for _, x := range [4]int{left, left + 1, right - 2, right - 1} {
			overlap4(
				p.filterPoint(x, y, width, height, samples), p.filterPoint(x, y+1, width, height, samples),
				p.filterPoint(x, y+2, width, height, samples), p.filterPoint(x, y+3, width, height, samples), legacy)
		}
	}
	for x := left + 2; x < right-2; x += 4 {
		for _, y := range [4]int{top, top + 1, bottom - 2, bottom - 1} {
			overlap4(
				p.filterPoint(x, y, width, height, samples), p.filterPoint(x+1, y, width, height, samples),
				p.filterPoint(x+2, y, width, height, samples), p.filterPoint(x+3, y, width, height, samples), legacy)
		}
	}
	if !legacy {
		for _, y := range [2]int{top, bottom - 2} {
			for _, x := range [2]int{left, right - 2} {
				overlap4(
					p.filterPoint(x, y, width, height, samples), p.filterPoint(x+1, y, width, height, samples),
					p.filterPoint(x, y+1, width, height, samples), p.filterPoint(x+1, y+1, width, height, samples), legacy)
			}
		}
	}
}

func (p transformPlane) filterChromaDCLP(rect image.Rectangle, legacy bool) {
	left, right := rect.Min.X, rect.Max.X
	top, bottom := rect.Min.Y, rect.Max.Y
	point := func(x, y int) *int64 { return p.filterPoint(x, y, 2, p.blocksHigh, false) }

	// The corners follow the change in their horizontal neighbors. A
	// one-macroblock-wide tile has no horizontal filtering on these rows.
	useResidual := !legacy && rect.Dx() > 2
	if useResidual {
		for _, y := range [2]int{top, bottom - 1} {
			*point(left, y) -= *point(left+1, y)
			*point(right-1, y) -= *point(right-2, y)
		}
	}

	for y := top + 1; y < bottom-1; y += 2 {
		for x := left + 1; x < right-1; x += 2 {
			overlap2x2(point(x, y), point(x+1, y), point(x, y+1), point(x+1, y+1), legacy)
		}
		overlap2(point(left, y), point(left, y+1), legacy)
		overlap2(point(right-1, y), point(right-1, y+1), legacy)
	}
	for x := left + 1; x < right-1; x += 2 {
		overlap2(point(x, top), point(x+1, top), legacy)
		overlap2(point(x, bottom-1), point(x+1, bottom-1), legacy)
	}
	if useResidual {
		for _, y := range [2]int{top, bottom - 1} {
			*point(left, y) += *point(left+1, y)
			*point(right-1, y) += *point(right-2, y)
		}
	}
}

func overlap2(pa, pb *int64, legacy bool) {
	a, b := *pa, *pb
	if legacy {
		b += (a + 4) >> 3
		a += (b + 2) >> 2
		b += (a + 4) >> 3
	} else {
		a, b = overlapRotate2(a, b, false)
	}
	*pa, *pb = a, b
}

func overlapRotate2(a, b int64, legacy bool) (int64, int64) {
	b += (a + 2) >> 2
	a += (b + 1) >> 1
	if !legacy {
		a += (b >> 5) + (b >> 9) + (b >> 13)
	}
	b += (a + 2) >> 2
	return a, b
}

func overlap2x2(pa, pb, pc, pd *int64, legacy bool) {
	a, b, c, d := *pa, *pb, *pc, *pd
	a += d
	b += c
	d -= (a + 1) >> 1
	c -= (b + 1) >> 1

	a, b = overlapRotate2(a, b, legacy)

	d += (a + 1) >> 1
	c += (b + 1) >> 1
	*pa, *pb, *pc, *pd = a-d, b-c, c, d
}

func overlap4(pa, pb, pc, pd *int64, legacy bool) {
	a, b, c, d := *pa, *pb, *pc, *pd
	a += d
	b += c
	d -= (a + 1) >> 1
	c -= (b + 1) >> 1

	if !legacy {
		a, d = overlapEdgeScale(a, d)
		b, c = overlapEdgeScale(b, c)
	}
	c -= (d + 1) >> 1
	d += (c + 1) >> 1
	d += (a + 1) >> 1
	c += (b + 1) >> 1
	a -= d
	b -= c
	if legacy {
		a += (d*3 + 16) >> 5
		b += (c*3 + 16) >> 5
		d += (a*3 + 8) >> 4
		c += (b*3 + 8) >> 4
		a += (d*3 + 16) >> 5
		b += (c*3 + 16) >> 5
	}
	*pa, *pb, *pc, *pd = a, b, c, d
}

func overlapEdgeScale(a, b int64) (int64, int64) {
	a, b = overlapScale(a, b, false)
	a += (b*3 + 4) >> 3
	b -= a >> 1
	return a + b, -b
}

func overlapScale(a, b int64, legacy bool) (int64, int64) {
	a += b
	b = (a >> 1) - b
	a += (b * 3) >> 3
	b += (a * 3) >> 4
	if !legacy {
		b += (a >> 7) - (a >> 10)
	}
	return a, b
}

func overlap4x4(p [16]*int64, samples, legacy bool) {
	for _, i := range [4]int{0, 1, 4, 5} {
		inverseButterfly(p[i], p[i^3], p[i^12], p[i^15], 0)
	}
	inverseOddOdd(p[10], p[11], p[14], p[15], true)
	for _, pair := range [4][2]int{{13, 12}, {9, 8}, {7, 3}, {6, 2}} {
		a, b := p[pair[0]], p[pair[1]]
		*a -= (*b + 1) >> 1
		*b += (*a + 1) >> 1
	}
	for _, i := range [4]int{0, 1, 4, 5} {
		a, b, c, d := p[i], p[i^3], p[i^12], p[i^15]
		*a, *d = overlapScale(*a, *d, legacy)
		if !samples {
			b, c = c, b
		}
		postButterfly(a, b, c, d)
	}
}

func postButterfly(pa, pb, pc, pd *int64) {
	a, b, c, d := *pa, *pb, *pc, *pd
	b -= c
	a += (d*3 + 4) >> 3
	d -= b >> 1
	c = ((a - b) >> 1) - c
	*pa, *pb, *pc, *pd = a-c, b+d, d, c
}

func compensateLegacyDC(p [16]*int64, quant int64, noHighpass bool) {
	for _, i := range [4]int{0, 1, 4, 5} {
		a, b, c, d := p[i], p[i^3], p[i^12], p[i^15]
		// Quantized or absent highpass coefficients can leave a small
		// checkerboard component after the original overlap filter.
		sum := (*a + *b + *c + *d) >> 1
		dc := (sum*595 + 65536) >> 17
		if !noHighpass && (dc <= -quant || dc >= quant) {
			continue
		}
		actual := (*a - *b - *c + *d) >> 1
		if actual > 0 {
			dc = max(0, min(dc, actual))
		} else {
			dc = min(0, max(dc, actual))
		}
		dc >>= 1
		*a -= dc
		*b += dc
		*c += dc
		*d -= dc
	}
}
