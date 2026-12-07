package jpeg2000

import (
	"image"
	"image/color"
	"image/draw"

	codec "github.com/mrjoshuak/go-jpeg2000"
)

func render(raw *codec.FloatImage, depth int, associated bool) image.Image {
	b := raw.Bounds()
	p := raw.Components
	maximum := uint32(1)<<depth - 1
	sample := func(c, i int) uint16 {
		v := uint32(max(float32(0), min(p[c][i], float32(maximum))))
		return uint16((v*65535 + maximum/2) / maximum)
	}
	if len(p) == 1 {
		if depth <= 8 {
			out := image.NewGray(b)
			for i := range out.Pix {
				out.Pix[i] = uint8(sample(0, i) >> 8)
			}
			return out
		}
		out := image.NewGray16(b)
		for i := range p[0] {
			out.SetGray16(i%b.Dx(), i/b.Dx(), color.Gray16{Y: sample(0, i)})
		}
		return out
	}
	var out draw.Image
	if depth <= 8 {
		out = image.NewNRGBA(b)
	} else {
		out = image.NewNRGBA64(b)
	}
	for i := range p[0] {
		r := sample(0, i)
		g, blue, a := r, r, uint16(65535)
		if len(p) >= 3 {
			g, blue = sample(1, i), sample(2, i)
		}
		if len(p) == 2 || len(p) == 4 {
			a = sample(len(p)-1, i)
		}
		c := color.NRGBA64{R: r, G: g, B: blue, A: a}
		if associated {
			c = color.NRGBA64Model.Convert(color.RGBA64(c)).(color.NRGBA64)
		}
		x, y := i%b.Dx(), i/b.Dx()
		if dst, ok := out.(*image.NRGBA); ok {
			dst.SetNRGBA(x, y, color.NRGBA{R: uint8(c.R >> 8), G: uint8(c.G >> 8), B: uint8(c.B >> 8), A: uint8(c.A >> 8)})
		} else {
			out.(*image.NRGBA64).SetNRGBA64(x, y, c)
		}
	}
	return out
}
