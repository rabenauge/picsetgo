package iff

import (
	"errors"
	"image"

	"github.com/rabenauge/picsetgo/internal/bitplane"
)

func renderTrueColor24(p *parsed, rowBytes int, readRow bitmapRows) (image.Image, error) {
	if p.head.Masking == maskHasTransparent {
		return nil, errors.New("transparent-color masking is not supported for 24-bit ILBM")
	}
	width, height := int(p.head.W), int(p.head.H)
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		row, err := readRow(y)
		if err != nil {
			return nil, err
		}
		dst := img.Pix[y*img.Stride:][:width*4]
		for x := 0; x < width; x += 8 {
			column := x / 8
			red := unpackChannel(row[column:], rowBytes)
			green := unpackChannel(row[8*rowBytes+column:], rowBytes)
			blue := unpackChannel(row[16*rowBytes+column:], rowBytes)
			alpha := ^uint64(0)
			if p.head.Masking == maskHasMask {
				alpha = bitplane.Expand(row[24*rowBytes+column]) * 255
			}
			for range min(8, width-x) {
				pixel := dst[:4]
				pixel[0], pixel[1], pixel[2], pixel[3] = byte(red), byte(green), byte(blue), byte(alpha)
				red, green, blue, alpha = red>>8, green>>8, blue>>8, alpha>>8
				dst = dst[4:]
			}
		}
	}
	return img, nil
}

// Unpack eight consecutive channel values from the eight bitplanes.
func unpackChannel(planes []byte, stride int) uint64 {
	return bitplane.Expand(planes[0]) |
		bitplane.Expand(planes[stride])<<1 |
		bitplane.Expand(planes[2*stride])<<2 |
		bitplane.Expand(planes[3*stride])<<3 |
		bitplane.Expand(planes[4*stride])<<4 |
		bitplane.Expand(planes[5*stride])<<5 |
		bitplane.Expand(planes[6*stride])<<6 |
		bitplane.Expand(planes[7*stride])<<7
}
