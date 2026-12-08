package rasterconvert

import "image"

// FlipNRGBA reverses the requested axes in place, preserving the image bounds.
func FlipNRGBA(img *image.NRGBA, horizontal, vertical bool) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if vertical {
		for y := range h / 2 {
			top := img.Pix[y*img.Stride:][:4*w]
			bottom := img.Pix[(h-1-y)*img.Stride:][:4*w]
			for i := range top {
				top[i], bottom[i] = bottom[i], top[i]
			}
		}
	}
	if horizontal {
		for y := range h {
			row := img.Pix[y*img.Stride:][:4*w]
			for x := range w / 2 {
				a, b := (*[4]byte)(row[4*x:]), (*[4]byte)(row[4*(w-1-x):])
				*a, *b = *b, *a
			}
		}
	}
}
