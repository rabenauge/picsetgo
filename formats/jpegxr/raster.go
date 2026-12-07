package jpegxr

import (
	"encoding/binary"
	"image"
)

type sampleScale struct {
	shift, restore int
	bias, max      int64
}

func outputScale(depth int, p planeHeader) sampleScale {
	s := sampleScale{bias: 128, max: 255}
	if depth == depth16 {
		s.bias = 32768 >> p.shift
		s.max = 65535
		s.restore = p.shift
	}
	bilevel := depth == depth1White || depth == depth1Black
	if bilevel {
		s.bias, s.max = 0, 1
	}
	if p.scaled {
		s.shift = 3
		s.bias <<= s.shift
		if depth == depth16 || bilevel {
			s.bias += 4
		} else {
			s.bias += 3
		}
	}
	return s
}

func (s sampleScale) sample(value int64) uint16 {
	return uint16(min(s.max, max(0, (value>>s.shift)<<s.restore)))
}

func renderImage(planes []decodedPlane, h streamHeader, f pixelFormat, mbWidth, mbHeight int) image.Image {
	rect := image.Rect(0, 0, h.width, h.height)
	scale := outputScale(h.depth, h.planeHeader)
	main := &planes[0]
	if f.cmyk {
		return renderCMYK(main, h, rect, mbWidth, scale)
	}
	if f.gray {
		if h.depth == depth16 {
			out := image.NewGray16(rect)
			for y := range h.height {
				for x := range h.width {
					value := nativeSample(main.blocks[0], mbWidth, 4, 4, x+h.left, y+h.top)
					binary.BigEndian.PutUint16(out.Pix[y*out.Stride+x*2:], scale.sample(value+scale.bias))
				}
			}
			return out
		}
		out := image.NewGray(rect)
		pixelScale := uint16(1)
		if scale.max == 1 {
			pixelScale = 255
		}
		for y := range h.height {
			for x := range h.width {
				value := nativeSample(main.blocks[0], mbWidth, 4, 4, x+h.left, y+h.top)
				out.Pix[y*out.Stride+x] = byte(scale.sample(value+scale.bias) * pixelScale)
			}
		}
		return out
	}

	var alphaScale sampleScale
	if h.alpha {
		alphaScale = outputScale(h.depth, planes[1].header)
	}
	var pix []byte
	var stride int
	var result image.Image
	if h.depth == depth16 {
		out := image.NewNRGBA64(rect)
		pix, stride = out.Pix, out.Stride
		result = out
		if f.premultiplied {
			result = (*image.RGBA64)(out)
		}
	} else {
		out := image.NewNRGBA(rect)
		pix, stride = out.Pix, out.Stride
		result = out
		if f.premultiplied {
			result = (*image.RGBA)(out)
		}
	}

	for y := range h.height {
		yy := y + h.top
		row := pix[y*stride : (y+1)*stride]
		for x := range h.width {
			xx := x + h.left
			r, g, b := rgbAt(main, mbWidth, mbHeight, xx, yy, scale.bias)
			red, green, blue := scale.sample(r), scale.sample(g), scale.sample(b)
			alpha := uint16(scale.max)
			if h.alpha {
				a := nativeSample(planes[1].blocks[0], mbWidth, 4, 4, xx, yy)
				alpha = alphaScale.sample(a + alphaScale.bias)

			}
			if h.depth == depth16 {
				i := x * 8
				binary.BigEndian.PutUint16(row[i:], red)
				binary.BigEndian.PutUint16(row[i+2:], green)
				binary.BigEndian.PutUint16(row[i+4:], blue)
				binary.BigEndian.PutUint16(row[i+6:], alpha)
			} else {
				i := x * 4
				row[i], row[i+1], row[i+2], row[i+3] = byte(red), byte(green), byte(blue), byte(alpha)
			}
		}
	}
	return result
}

func renderCMYK(p *decodedPlane, h streamHeader, rect image.Rectangle, mbWidth int, scale sampleScale) *image.CMYK {
	out := image.NewCMYK(rect)
	bias := int64(128) << scale.shift
	rounding := scale.bias - bias
	for y := range h.height {
		yy := y + h.top
		row := out.Pix[y*out.Stride : (y+1)*out.Stride]
		for x := range h.width {
			xx := x + h.left
			m := bias - nativeSample(p.blocks[0], mbWidth, 4, 4, xx, yy)
			c := nativeSample(p.blocks[1], mbWidth, 4, 4, xx, yy)
			yellow := -nativeSample(p.blocks[2], mbWidth, 4, 4, xx, yy)
			k := nativeSample(p.blocks[3], mbWidth, 4, 4, xx, yy) + rounding
			// Reverse the YUVK lifting steps, including the sample biases.
			k -= (m + 1) >> 1
			m += k - (c >> 1)
			c += m - ((yellow + 1) >> 1)
			yellow += c
			i := x * 4
			row[i], row[i+1] = byte(scale.sample(c)), byte(scale.sample(m))
			row[i+2], row[i+3] = byte(scale.sample(yellow)), byte(scale.sample(k))
		}
	}
	return out
}

func rgbAt(p *decodedPlane, mbWidth, mbHeight, x, y int, bias int64) (r, g, b int64) {
	g = nativeSample(p.blocks[0], mbWidth, 4, 4, x, y) + bias
	if p.header.channels == 1 {
		return g, g, g
	}
	u := chromaSample(p.blocks[1], p.header, mbWidth, mbHeight, x, y)
	v := chromaSample(p.blocks[2], p.header, mbWidth, mbHeight, x, y)
	// Invert the reversible YUV-to-RGB lifting steps (T.832 §9.10.4).
	t := -u
	g -= t >> 1
	r = t + g - ((v + 1) >> 1)
	return r, g, v + r
}

func nativeSample(blocks []int64, mbWidth, bw, bh, x, y int) int64 {
	width, height := bw*4, bh*4
	mb := (y/height*mbWidth + x/width) * width * height
	return blocks[mb+sampleIndex(bh, x%width, y%height)]
}

// Chroma is expanded vertically before horizontally, matching the reference
// decoder for co-sited samples and using the T.832 centering weights otherwise.
func chromaSample(blocks []int64, h planeHeader, mbWidth, mbHeight, x, y int) int64 {
	if h.colorFormat == yuv444 {
		return nativeSample(blocks, mbWidth, 4, 4, x, y)
	}
	left, right, weight := upsampleTaps(x, mbWidth*8, h.chromaX)
	if h.colorFormat == yuv422 {
		a := nativeSample(blocks, mbWidth, 2, 4, left, y)
		if weight == 0 || left == right {
			return a
		}
		b := nativeSample(blocks, mbWidth, 2, 4, right, y)
		return interpolate(a, b, weight)
	}
	top, bottom, downWeight := upsampleTaps(y, mbHeight*8, h.chromaY)
	column := func(x int) int64 {
		a := nativeSample(blocks, mbWidth, 2, 2, x, top)
		if downWeight == 0 || top == bottom {
			return a
		}
		b := nativeSample(blocks, mbWidth, 2, 2, x, bottom)
		return interpolate(a, b, downWeight)
	}
	a := column(left)
	if weight == 0 || left == right {
		return a
	}
	return interpolate(a, column(right), weight)
}

func upsampleTaps(index, length, centering int) (primary, neighbor, weight int) {
	k := index / 2
	if index%2 == 0 {
		return k, max(0, k-1), centering
	}
	return k, min(length-1, k+1), 4 - centering
}

func interpolate(primary, neighbor int64, weight int) int64 {
	return (primary*int64(8-weight) + neighbor*int64(weight) + 4) >> 3
}
