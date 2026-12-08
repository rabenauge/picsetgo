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
	index := nativeIndex(mbWidth, 4, 4, x, y)
	g = p.blocks[0][index] + bias
	if p.header.channels == 1 {
		return g, g, g
	}
	var u, v int64
	if p.header.colorFormat == yuv444 {
		u, v = p.blocks[1][index], p.blocks[2][index]
	} else {
		uv := subsampledChroma(p, mbWidth, mbHeight, x, y)
		u, v = uv.u, uv.v
	}
	// Invert the reversible YUV-to-RGB lifting steps (T.832 §9.10.4).
	t := -u
	g -= t >> 1
	r = t + g - ((v + 1) >> 1)
	return r, g, v + r
}

func nativeSample(blocks []int64, mbWidth, bw, bh, x, y int) int64 {
	return blocks[nativeIndex(mbWidth, bw, bh, x, y)]
}

func nativeIndex(mbWidth, bw, bh, x, y int) int {
	width, height := bw*4, bh*4
	mb := (y/height*mbWidth + x/width) * width * height
	return mb + sampleIndex(bh, x%width, y%height)
}

type chromaPair struct {
	u, v int64
}

func (p *decodedPlane) chromaAt(index int) chromaPair {
	return chromaPair{p.blocks[1][index], p.blocks[2][index]}
}

func (a chromaPair) interpolate(b chromaPair, weight int) chromaPair {
	return chromaPair{interpolate(a.u, b.u, weight), interpolate(a.v, b.v, weight)}
}

// Both chroma planes use the same positions and centering weights.
// Round the vertical interpolation before the horizontal one (T.832).
func subsampledChroma(p *decodedPlane, mbWidth, mbHeight, x, y int) chromaPair {
	left, right, weight := upsampleTaps(x, mbWidth*8, p.header.chromaX)
	if p.header.colorFormat == yuv422 {
		a := p.chromaAt(nativeIndex(mbWidth, 2, 4, left, y))
		if weight == 0 || left == right {
			return a
		}
		return a.interpolate(p.chromaAt(nativeIndex(mbWidth, 2, 4, right, y)), weight)
	}
	top, bottom, downWeight := upsampleTaps(y, mbHeight*8, p.header.chromaY)
	column := func(cx int) chromaPair {
		a := p.chromaAt(nativeIndex(mbWidth, 2, 2, cx, top))
		if downWeight == 0 || top == bottom {
			return a
		}
		return a.interpolate(p.chromaAt(nativeIndex(mbWidth, 2, 2, cx, bottom)), downWeight)
	}
	a := column(left)
	if weight == 0 || left == right {
		return a
	}
	return a.interpolate(column(right), weight)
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
