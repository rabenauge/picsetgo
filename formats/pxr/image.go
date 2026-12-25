package pxr

import (
	"encoding/binary"
	"image"
	"image/color"
)

// Image12 retains the original 12-bit fixed-point codes in row-major
// order. Pix contains one code per grayscale pixel or four RGBA codes.
// An omitted alpha channel is filled with 2048 (opaque).
type Image12 struct {
	Pix   []uint16
	rect  image.Rectangle
	model color.Model
}

func (im *Image12) Bounds() image.Rectangle { return im.rect }

func (im *Image12) ColorModel() color.Model { return im.model }

// 2048 represents 1.0, while codes 3072 through 4095 are negative.
func display(v uint16) uint16 {
	if v >= 3072 {
		return 0
	}
	if v >= 2048 {
		return 65535
	}
	return uint16((uint32(v)*65535 + 1024) / 2048)
}

func (im *Image12) At(x, y int) color.Color {
	if !image.Pt(x, y).In(im.rect) {
		return color.NRGBA64{}
	}
	i := y*im.rect.Dx() + x
	if im.model == color.Gray16Model {
		return color.Gray16{Y: display(im.Pix[i])}
	}
	p := im.Pix[4*i:]
	r, g, b, a := display(p[0]), display(p[1]), display(p[2]), display(p[3])
	if im.model == color.RGBA64Model {
		return color.RGBA64{R: min(r, a), G: min(g, a), B: min(b, a), A: a}
	}
	return color.NRGBA64{R: r, G: g, B: b, A: a}
}

type raster struct {
	img          image.Image
	pix          []byte
	wide         []uint16
	mask         int
	mono, matted bool
}

func newRaster(h Header) *raster {
	r := &raster{mask: h.Mask, mono: h.Channels() == 1, matted: h.HasAlpha() && h.AlphaMode == 0}
	bounds := image.Rect(0, 0, h.Width, h.Height)
	if h.Depth() == 12 {
		n := h.Width * h.Height
		if !r.mono {
			n *= 4
		}
		r.wide = make([]uint16, n)
		if !r.mono && !h.HasAlpha() {
			for i := 3; i < n; i += 4 {
				r.wide[i] = 2048
			}
		}
		r.img = &Image12{Pix: r.wide, rect: bounds, model: model(h)}
	} else if r.mono {
		im := image.NewGray(bounds)
		r.img, r.pix = im, im.Pix
	} else if r.matted {
		im := image.NewRGBA(bounds)
		r.img, r.pix = im, im.Pix
	} else {
		im := image.NewNRGBA(bounds)
		r.img, r.pix = im, im.Pix
		if !h.HasAlpha() {
			for i := 3; i < len(r.pix); i += 4 {
				r.pix[i] = 255
			}
		}
	}
	return r
}

func (r *raster) put(i int, src, alpha []byte) {
	if r.mono {
		if r.wide != nil {
			r.wide[i] = binary.LittleEndian.Uint16(src) & 4095
		} else {
			r.pix[i] = src[0]
		}
		return
	}
	p := 4 * i
	if r.mask == 14 && r.wide == nil {
		copy(r.pix[p:p+3], src[:3])
		return
	}
	for c := range 4 {
		if r.mask&(8>>c) == 0 {
			continue
		}
		if c == 3 && alpha != nil {
			src = alpha
		}
		if r.wide != nil {
			r.wide[p+c] = binary.LittleEndian.Uint16(src) & 4095
			src = src[2:]
		} else {
			r.pix[p+c] = src[0]
			src = src[1:]
		}
	}
	if r.matted && r.wide == nil {
		for c := range 3 {
			r.pix[p+c] = min(r.pix[p+c], r.pix[p+3])
		}
	}
}
