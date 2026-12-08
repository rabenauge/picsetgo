package rasterconvert

// OpaqueRGBRow converts packed pixels with byte-sized channels into RGBA.
// The offsets select the color bytes within each source pixel.
func OpaqueRGBRow(dst, src []byte, pixelBytes, red, green, blue int) {
	for i := 0; i < len(dst); i += 4 {
		pixel := dst[i : i+4]
		pixel[0], pixel[1], pixel[2], pixel[3] = src[red], src[green], src[blue], 255
		src = src[pixelBytes:]
	}
}

// ExpandRGB8 writes tightly packed R, RG, RGB or RGBA texels to NRGBA.
// With bgr set, the source stores the blue channel before red.
func ExpandRGB8(dst, src []byte, channels int, bgr bool) {
	switch channels {
	case 1:
		for x := range len(dst) / 4 {
			*(*[4]byte)(dst[4*x:]) = [4]byte{src[x], 0, 0, 255}
		}
	case 2:
		for x := range len(dst) / 4 {
			*(*[4]byte)(dst[4*x:]) = [4]byte{src[2*x], src[2*x+1], 0, 255}
		}
	case 3:
		if bgr {
			OpaqueRGBRow(dst, src, 3, 2, 1, 0)
		} else {
			OpaqueRGBRow(dst, src, 3, 0, 1, 2)
		}
	case 4:
		if !bgr {
			copy(dst, src)
			return
		}
		for i := 0; i < len(dst); i += 4 {
			p := src[i : i+4]
			*(*[4]byte)(dst[i:]) = [4]byte{p[2], p[1], p[0], p[3]}
		}
	}
}
