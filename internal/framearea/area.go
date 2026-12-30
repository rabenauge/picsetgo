// Package framearea finds the canvas area to replace in an animation.
package framearea

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
)

// Tracker compares displayed canvases of equal size in playback order.
type Tracker struct {
	// Reused is set for GIF playback, which modifies one NRGBA canvas
	// between callbacks. Other animations already own immutable frames.
	Reused bool
	prev   image.Image
}

// Next returns canvas-relative coordinates. The first frame covers the
// canvas. An empty rectangle means the frame repeats the previous one.
func (t *Tracker) Next(src image.Image) image.Rectangle {
	r := image.Rectangle{Max: src.Bounds().Size()}
	if t.prev != nil {
		r = changed(t.prev, src)
	}
	if !t.Reused {
		t.prev = src
	} else {
		if t.prev == nil {
			t.prev = image.NewNRGBA(r)
		}
		draw.Draw(t.prev.(*image.NRGBA), r, src, r.Min.Add(src.Bounds().Min), draw.Src)
	}
	return r
}

// Compare straight samples, including RGB under zero alpha. Comparing
// premultiplied RGBA alone would miss invisible color and low-bit changes.
func changed(a, b image.Image) image.Rectangle {
	size := a.Bounds().Size()
	var ap, bp []byte
	var as, bs, step int
	switch p := a.(type) {
	case *image.NRGBA:
		if q, ok := b.(*image.NRGBA); ok {
			ap, bp, as, bs, step = p.Pix, q.Pix, p.Stride, q.Stride, 4
		}
	case *image.NRGBA64:
		if q, ok := b.(*image.NRGBA64); ok {
			ap, bp, as, bs, step = p.Pix, q.Pix, p.Stride, q.Stride, 8
		}
	case *image.RGBA:
		if q, ok := b.(*image.RGBA); ok {
			ap, bp, as, bs, step = p.Pix, q.Pix, p.Stride, q.Stride, 4
		}
	case *image.RGBA64:
		if q, ok := b.(*image.RGBA64); ok {
			ap, bp, as, bs, step = p.Pix, q.Pix, p.Stride, q.Stride, 8
		}
	}
	amin, bmin := a.Bounds().Min, b.Bounds().Min
	var area image.Rectangle
	for y := range size.Y {
		left, right := 0, size.X
		if step != 0 {
			s := ap[y*as : y*as+size.X*step]
			t := bp[y*bs : y*bs+size.X*step]
			if bytes.Equal(s, t) {
				continue
			}
			i, j := 0, len(s)-1
			for s[i] == t[i] {
				i++
			}
			for s[j] == t[j] {
				j--
			}
			left, right = i/step, j/step+1
		} else {
			equal := func(x int) bool {
				return same(a.At(x+amin.X, y+amin.Y), b.At(x+bmin.X, y+bmin.Y))
			}
			for left < right && equal(left) {
				left++
			}
			if left == right {
				continue
			}
			for right > left+1 && equal(right-1) {
				right--
			}
		}
		area = area.Union(image.Rect(left, y, right, y+1))
	}
	return area
}

func same(a, b color.Color) bool {
	switch v := a.(type) {
	case color.NRGBA:
		return v == b
	case color.NRGBA64:
		return v == b
	}
	switch b.(type) {
	case color.NRGBA, color.NRGBA64:
		return false
	}
	r, g, blue, alpha := a.RGBA()
	x, y, z, w := b.RGBA()
	return r == x && g == y && blue == z && alpha == w
}
