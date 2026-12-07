package jpegxr

// The inverse transform lifting operations and coefficient order are adapted
// from jxrlib (Copyright © Microsoft Corp.). See LICENSE.jxrlib.

var sampleInBlock = [4][4]int{
	{0, 1, 5, 4},
	{2, 3, 7, 6},
	{10, 11, 15, 14},
	{8, 9, 13, 12},
}

func sampleIndex(blocksHigh, x, y int) int {
	return blockDCIndex(blocksHigh, x>>2, y>>2) + sampleInBlock[y&3][x&3]
}

func blockDCIndex(blocksHigh, x, y int) int {
	return (x*blocksHigh + y) << 4
}

// inversePlane reconstructs a plane in place. Every 4×4 block starts with its
// DC/LP coefficient, so the first transform and overlap pass can work in the
// same storage used for HP coefficients and the final samples.
func inversePlane(blocks []int64, mbWidth, mbHeight, blocksWide, blocksHigh, overlap int, scaled, chroma, hardTiles, legacy bool, tileX, tileY []int, legacyHP []int64) {
	stride := blocksWide * blocksHigh * 16
	for i := 0; i < len(blocks); i += stride {
		p := blocks[i : i+stride]
		if blocksWide == 4 {
			inverseDCLP4x4(p)
		} else if blocksHigh == 2 {
			inverseButterfly(&p[0], &p[32], &p[16], &p[48], 0)
		} else {
			p[0] -= (p[32] + 1) >> 1
			p[32] += p[0]
			inverseButterfly(&p[0], &p[64], &p[16], &p[80], 0)
			inverseButterfly(&p[32], &p[96], &p[48], &p[112], 0)
		}
		if scaled && chroma {
			for j := 0; j < blocksWide*blocksHigh*16; j += 16 {
				p[j] *= 2
			}
		}
	}

	if !hardTiles {
		tileX, tileY = []int{0, mbWidth}, []int{0, mbHeight}
	}
	plane := transformPlane{blocks, mbWidth, blocksWide, blocksHigh}

	if overlap == 2 {
		plane.filterTiles(tileX, tileY, false, legacy, nil)
	}

	for i := 0; i < len(blocks); i += 16 {
		inverseSample4x4((*[16]int64)(blocks[i : i+16]))
	}

	if overlap != 0 {
		plane.filterTiles(tileX, tileY, true, legacy, legacyHP)
	}
}

func inverseDCLP4x4(p []int64) {
	inverseOdd(&p[32], &p[48], &p[96], &p[112])
	inverseOdd(&p[128], &p[192], &p[144], &p[208])
	inverseOddOdd(&p[160], &p[224], &p[176], &p[240], false)
	inverseButterfly(&p[0], &p[64], &p[16], &p[80], 1)

	inverseButterfly(&p[0], &p[192], &p[48], &p[240], 0)
	inverseButterfly(&p[64], &p[128], &p[112], &p[176], 0)
	inverseButterfly(&p[16], &p[208], &p[32], &p[224], 0)
	inverseButterfly(&p[80], &p[144], &p[96], &p[160], 0)
}

func inverseSample4x4(p *[16]int64) {
	inverseButterfly(&p[0], &p[1], &p[2], &p[3], 1)
	inverseOdd(&p[5], &p[4], &p[7], &p[6])
	inverseOdd(&p[10], &p[8], &p[11], &p[9])
	inverseOddOdd(&p[15], &p[14], &p[13], &p[12], false)

	for i := 0; i < 4; i++ {
		inverseButterfly(&p[i], &p[i+4], &p[i+8], &p[i+12], 0)
	}
}

func inverseButterfly(pa, pb, pc, pd *int64, round int64) {
	a, b, c, d := *pa, *pb, *pc, *pd
	a += d
	b -= c
	t := (a - b + round) >> 1
	c, d = t-d, t-c
	*pa, *pb, *pc, *pd = a-d, b+c, c, d
}

func inverseOdd(pa, pb, pc, pd *int64) {
	a, b, c, d := *pa, *pb, *pc, *pd
	b += d
	a -= c
	d -= b >> 1
	c += (a + 1) >> 1

	a -= (b*3 + 4) >> 3
	b += (a*3 + 4) >> 3
	c -= (d*3 + 4) >> 3
	d += (c*3 + 4) >> 3

	c -= (b + 1) >> 1
	d = ((a + 1) >> 1) - d
	*pa, *pb, *pc, *pd = a-d, b+c, c, d
}

func inverseOddOdd(pa, pb, pc, pd *int64, overlap bool) {
	a, b, c, d := *pa, *pb, *pc, *pd
	d += a
	c -= b
	halfD, halfC := d>>1, c>>1
	a -= halfD
	b += halfC

	roundA, roundB := int64(3), int64(3)
	if overlap {
		roundA, roundB = 6, 2
	}
	a -= (b*3 + roundA) >> 3
	b += (a*3 + roundB) >> 2
	a -= (b*3 + 4) >> 3

	b -= halfC
	a += halfD
	c += b
	d -= a
	if !overlap {
		b, c = -b, -c
	}
	*pa, *pb, *pc, *pd = a, b, c, d
}
