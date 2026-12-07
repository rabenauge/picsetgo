package iff

import (
	"errors"
	"image"
)

// Each byte lane contains the bit for one pixel, leftmost pixel first.
var spreadPlaneByte = func() [256]uint64 {
	var table [256]uint64
	for value := range table {
		for pixel := range 8 {
			bit := uint64(value>>uint(7-pixel)) & 1
			table[value] |= bit << uint(pixel*8)
		}
	}
	return table
}()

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
			var red, green, blue uint64
			for bit := range 8 {
				offset := bit*rowBytes + column
				red |= spreadPlaneByte[row[offset]] << uint(bit)
				green |= spreadPlaneByte[row[8*rowBytes+offset]] << uint(bit)
				blue |= spreadPlaneByte[row[16*rowBytes+offset]] << uint(bit)
			}
			alpha := ^uint64(0)
			if p.head.Masking == maskHasMask {
				alpha = spreadPlaneByte[row[24*rowBytes+column]] * 255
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
