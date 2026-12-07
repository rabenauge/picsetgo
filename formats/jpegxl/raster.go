package jpegxl

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo/internal/gojxl/jxl"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

func rasterModel(h *jxl.ImageHeader) color.Model {
	deep := h.BitDepth.Float || h.BitDepth.BitsPerSample > 8
	alphaIndex := h.AlphaChannel()
	if alphaIndex >= 0 {
		a := h.ExtraChannels[alphaIndex]
		deep = deep || a.BitDepth.Float || a.BitDepth.BitsPerSample > 8
		if a.AlphaAssociated {
			if deep {
				return color.RGBA64Model
			}
			return color.RGBAModel
		}
	} else if h.IsGrey() {
		if deep {
			return color.Gray16Model
		}
		return color.GrayModel
	}

	if deep {
		return color.NRGBA64Model
	}
	return color.NRGBAModel
}

// rasterize renders the decoded output-space samples into a standard Go image.
// The 16-bit models also represent floating-point inputs, by clipping samples
// to [0,1] and quantizing to 16 bits.
func rasterize(h *jxl.ImageHeader, f *jxl.Frame) (image.Image, error) {
	if h == nil || f == nil {
		return nil, errors.New("missing JPEG XL frame or image header")
	}
	w, height := f.Width, f.Height
	count, err := imagelimit.PixelCount(w, height)
	if err != nil {
		return nil, err
	}
	validPlane := func(p *jxl.Plane) bool {
		return p != nil && p.W == w && p.H == height && len(p.Pix) >= count
	}
	for _, p := range f.Color {
		if !validPlane(p) {
			return nil, errors.New("invalid JPEG XL frame color plane")
		}
	}
	var alpha *jxl.Plane
	if i := h.AlphaChannel(); i >= 0 {
		if i >= len(f.EC) || !validPlane(f.EC[i]) {
			return nil, errors.New("invalid JPEG XL frame alpha plane")
		}
		alpha = f.EC[i]
	}
	if h.Orientation > 8 {
		return nil, errors.New("invalid JPEG XL orientation")
	}

	model := rasterModel(h)
	gray := model == color.GrayModel || model == color.Gray16Model
	deep := model == color.Gray16Model || model == color.RGBA64Model || model == color.NRGBA64Model
	associated := model == color.RGBAModel || model == color.RGBA64Model
	bpp, maxSample := 1, uint16(255)
	if deep {
		bpp, maxSample = 2, 65535
	}
	if !gray {
		bpp *= 4
	}
	var rowFloats int
	if h.XYBEncoded {
		// RGBRow may convert XYB into the image's output space on demand.
		rowFloats = 3 * w
	}
	if _, err = imagelimit.Add(count*bpp, 4*rowFloats); err != nil {
		return nil, err
	}

	rect := image.Rect(0, 0, w, height)
	if h.Orientation > 4 {
		rect.Max = image.Pt(height, w)
	}
	var img image.Image
	var pix []byte
	switch model {
	case color.GrayModel:
		out := image.NewGray(rect)
		img, pix = out, out.Pix
	case color.Gray16Model:
		out := image.NewGray16(rect)
		img, pix = out, out.Pix
	case color.RGBAModel:
		out := image.NewRGBA(rect)
		img, pix = out, out.Pix
	case color.RGBA64Model:
		out := image.NewRGBA64(rect)
		img, pix = out, out.Pix
	case color.NRGBA64Model:
		out := image.NewNRGBA64(rect)
		img, pix = out, out.Pix
	default:
		out := image.NewNRGBA(rect)
		img, pix = out, out.Pix
	}

	start, stepX, stepY := rasterPlacement(h.Orientation, w, height)
	row := make([]float32, rowFloats)
	for y := 0; y < height; y++ {
		r, g, b := f.RGBRow(y, row)
		offset := (start + stepY*y) * bpp
		if gray {
			for _, v := range r {
				s := rasterSample(v, maxSample)
				if deep {
					binary.BigEndian.PutUint16(pix[offset:], s)
				} else {
					pix[offset] = byte(s)
				}
				offset += stepX * bpp
			}
			continue
		}

		var a []float32
		if alpha != nil {
			a = alpha.Row(y)
		}
		for x := range r {
			rv, gv, bv := rasterSample(r[x], maxSample), rasterSample(g[x], maxSample), rasterSample(b[x], maxSample)
			av := maxSample
			if a != nil {
				av = rasterSample(a[x], maxSample)
			}
			if associated {
				// The core already represents these channels as associated.
				rv, gv, bv = min(rv, av), min(gv, av), min(bv, av)
			}
			if deep {
				p := pix[offset : offset+8]
				binary.BigEndian.PutUint16(p[0:2], rv)
				binary.BigEndian.PutUint16(p[2:4], gv)
				binary.BigEndian.PutUint16(p[4:6], bv)
				binary.BigEndian.PutUint16(p[6:8], av)
			} else {
				p := pix[offset : offset+4]
				p[0], p[1], p[2], p[3] = byte(rv), byte(gv), byte(bv), byte(av)
			}
			offset += stepX * bpp
		}
	}
	return img, nil
}

func rasterSample(v float32, largest uint16) uint16 {
	if !(v > 0) {
		return 0
	}
	if v >= 1 {
		return largest
	}
	return uint16(v*float32(largest) + 0.5)
}

// rasterPlacement gives the starting destination pixel and steps taken as
// source coordinates advance horizontally and vertically.
func rasterPlacement(orientation uint32, w, h int) (start, stepX, stepY int) {
	switch orientation {
	case 2:
		return w - 1, -1, w
	case 3:
		return w*h - 1, -1, -w
	case 4:
		return (h - 1) * w, 1, -w
	case 5:
		return 0, h, 1
	case 6:
		return h - 1, h, -1
	case 7:
		return w*h - 1, -h, -1
	case 8:
		return (w - 1) * h, -h, 1
	default:
		return 0, 1, w
	}
}
