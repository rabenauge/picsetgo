package jpegxr

import (
	"errors"
	"image"
	"image/color"
	"math"
)

// FloatImage retains native floating-point JPEG XR samples in Pix. They are
// stored as grayscale, RGB or RGBA in scanline order, with Stride measured in
// float32 samples. Half-float samples are expanded exactly to float32.
// Premultiplied describes the association of the native samples with alpha.
//
// The image.Image view is a 16-bit SDR preview. It assumes linear sRGB/Rec.709
// primaries and uses luminance Reinhard tone mapping. Use the native samples
// for HDR processing or when applying the source color profile separately.
type FloatImage struct {
	Rect          image.Rectangle
	Pix           []float32
	Stride        int
	Channels      int
	Premultiplied bool
}

func newFloatImage(rect image.Rectangle, channels int, premultiplied bool) *FloatImage {
	stride := rect.Dx() * channels
	return &FloatImage{
		Rect: rect, Pix: make([]float32, stride*rect.Dy()), Stride: stride,
		Channels: channels, Premultiplied: premultiplied,
	}
}

func (p *FloatImage) Bounds() image.Rectangle { return p.Rect }
func (p *FloatImage) ColorModel() color.Model { return color.NRGBA64Model }

// NativeRGBAFloat32At returns the stored sample values and alpha association.
// Grayscale is returned as equal RGB components and missing alpha as 1.
func (p *FloatImage) NativeRGBAFloat32At(x, y int) (r, g, b, a float32) {
	if !image.Pt(x, y).In(p.Rect) {
		return 0, 0, 0, 0
	}
	i := (y-p.Rect.Min.Y)*p.Stride + (x-p.Rect.Min.X)*p.Channels
	r = p.Pix[i]
	g, b, a = r, r, 1
	if p.Channels >= 3 {
		g, b = p.Pix[i+1], p.Pix[i+2]
	}
	if p.Channels == 4 {
		a = p.Pix[i+3]
	}
	return
}

// RGBAFloat32At returns associated HDR samples, consistent with Go RGBA
// conventions. NativeRGBAFloat32At preserves unassociated RGB at zero alpha.
func (p *FloatImage) RGBAFloat32At(x, y int) (r, g, b, a float32) {
	r, g, b, a = p.NativeRGBAFloat32At(x, y)
	if !p.Premultiplied {
		r, g, b = r*a, g*a, b*a
	}
	return
}

// PremultipliedRGBAFloat32At exposes linear associated samples to HDR encoders.
func (p *FloatImage) PremultipliedRGBAFloat32At(x, y int) (r, g, b, a float32) {
	return p.RGBAFloat32At(x, y)
}

func (p *FloatImage) At(x, y int) color.Color {
	r, g, b, a := p.NativeRGBAFloat32At(x, y)
	alpha := float64(a)
	if alpha <= 0 || math.IsNaN(alpha) || math.IsInf(alpha, 0) {
		return color.NRGBA64{}
	}
	rgb := [3]float64{float64(r), float64(g), float64(b)}
	for i, v := range rgb {
		if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			rgb[i] = 0
		} else if p.Premultiplied {
			rgb[i] = v / alpha
		}
	}
	denominator := 1 + 0.2126*rgb[0] + 0.7152*rgb[1] + 0.0722*rgb[2]
	for i, v := range rgb {
		v = min(v/denominator, 1)
		if v <= 0.0031308 {
			rgb[i] = 12.92 * v
		} else {
			rgb[i] = 1.055*math.Pow(v, 1/2.4) - 0.055
		}
	}
	return color.NRGBA64{
		R: uint16(math.Round(rgb[0] * 65535)), G: uint16(math.Round(rgb[1] * 65535)),
		B: uint16(math.Round(rgb[2] * 65535)), A: uint16(math.Round(min(alpha, 1) * 65535)),
	}
}

type floatScale struct {
	mantissa, exponentBias int
	bias                   int64
	shift                  int
	half                   bool
}

func newFloatScale(depth int, p planeHeader) floatScale {
	s := floatScale{half: depth == depth16F, mantissa: p.mantissa, exponentBias: p.exponentBias}
	if p.scaled {
		s.bias, s.shift = 3, 3
	}
	return s
}

// sample implements the postscaling conversion in T.832 §9.10.7.3.
func (s floatScale) sample(value int64) (float32, bool) {
	v := value >> s.shift
	var sign uint32
	if v < 0 {
		sign = 1 << 31
		v = -v
	}
	if s.half {
		bits := uint32(min(v, 32767))
		exp, mant := bits>>10, bits&1023
		switch exp {
		case 0:
			if mant == 0 {
				return math.Float32frombits(sign), true
			}
			f := float32(math.Ldexp(float64(mant), -24))
			return math.Float32frombits(sign | math.Float32bits(f)), true
		case 31:
			return math.Float32frombits(sign | 0x7f800000 | mant<<13), true
		default:
			return math.Float32frombits(sign | (exp+112)<<23 | mant<<13), true
		}
	}
	leading := int64(1) << s.mantissa
	e := v >> s.mantissa
	m := (v & (leading - 1)) | leading
	if e == 0 {
		m ^= leading
		e = 1
	}
	e += 127 - int64(s.exponentBias)
	for m > 0 && m < leading && e > 1 {
		e--
		m <<= 1
	}
	if m < leading {
		e = 0
	} else {
		m ^= leading
	}
	if e < 0 || e > 255 {
		return 0, false
	}
	return math.Float32frombits(sign | uint32(e)<<23 | uint32(m)<<(23-s.mantissa)), true
}

func renderFloatImage(planes []decodedPlane, h streamHeader, f pixelFormat, mbWidth, mbHeight int) (image.Image, error) {
	channels := f.imageChannels()
	out := newFloatImage(image.Rect(0, 0, h.width, h.height), channels, f.premultiplied)
	main := &planes[0]
	scale := newFloatScale(h.depth, main.header)
	var alphaScale floatScale
	if h.alpha {
		alphaScale = newFloatScale(h.depth, planes[1].header)
	}
	for y := range h.height {
		for x := range h.width {
			xx, yy := x+h.left, y+h.top
			i := y*out.Stride + x*channels
			r, g, b := rgbAt(main, mbWidth, mbHeight, xx, yy, scale.bias)
			values := [...]int64{r, g, b}
			for c := 0; c < min(channels, 3); c++ {
				sample, ok := scale.sample(values[c])
				if !ok {
					return nil, errors.New("JPEG XR float sample exponent exceeds 8-bit range")
				}
				out.Pix[i+c] = sample
			}
			if channels == 4 {
				a := float32(1)
				if h.alpha {
					v := nativeSample(planes[1].blocks[0], mbWidth, 4, 4, xx, yy)
					var ok bool
					a, ok = alphaScale.sample(v + alphaScale.bias)
					if !ok {
						return nil, errors.New("JPEG XR float alpha exponent exceeds 8-bit range")
					}
				}
				out.Pix[i+3] = a
			}
		}
	}
	return out, nil
}
