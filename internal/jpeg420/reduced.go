package jpeg420

// reducedIDCT reconstructs a low-pass 4x4, 2x2 or 1x1 block. Keeping the
// original 8x8 normalization makes a constant block identical at every size.
func reducedIDCT(b *block, shift uint, dst []byte, stride int) {
	switch shift {
	case 3:
		dst[0] = clip((b[0] + 4) >> 3)
	case 2:
		a, c := b[0]+b[8]+4, b[0]-b[8]+4
		x, y := b[1]+b[9], b[1]-b[9]
		dst[0], dst[1] = clip((a+x)>>3), clip((a-x)>>3)
		dst[stride], dst[stride+1] = clip((c+y)>>3), clip((c-y)>>3)
	case 1:
		for i := 0; i < 32; i += 8 {
			b[i], b[i+1], b[i+2], b[i+3] = idct4(b[i], b[i+1], b[i+2], b[i+3])
		}
		for x := range 4 {
			u, v, w, z := idct4(b[x], b[x+8], b[x+16], b[x+24])
			dst[x], dst[stride+x] = clip((u+4)>>3), clip((v+4)>>3)
			dst[2*stride+x], dst[3*stride+x] = clip((w+4)>>3), clip((z+4)>>3)
		}
	}
}

// Fixed-point sqrt(2)*cos(pi/8) and sqrt(2)*cos(3*pi/8), scaled by 2^12.
func idct4(a, b, c, d int32) (int32, int32, int32, int32) {
	x := (5352*b + 2217*d + 2048) >> 12
	y := (2217*b - 5352*d + 2048) >> 12
	return a + c + x, a - c + y, a - c - y, a + c - x
}
