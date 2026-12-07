package pvr

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/texturebc"
)

// PVR v3 channel types for ordinary unsigned normalized short and signed
// floating-point channels. Each channel is a separate file-endian word.
const (
	powerUNorm16 = 4
	powerFloat   = 12
)

func widePowerConfig(id uint64, channelType uint32) (int, string, color.Model, error) {
	width := byte(id >> 32)
	suffix := " UNORM"
	switch channelType {
	case powerUNorm16:
		if width != 16 {
			return 0, "", nil, errors.New("PowerVR unsigned normalized short requires 16-bit channels")
		}
	case powerFloat:
		if width != 16 && width != 32 {
			return 0, "", nil, errors.New("unsupported PowerVR floating-point channel width")
		}
		suffix = " FLOAT"
	default:
		return 0, "", nil, fmt.Errorf("unsupported PowerVR wide channel type %d", channelType)
	}
	size := 0
	var name strings.Builder
	var assigned byte
	for i := range 4 {
		ch, n := byte(id>>(8*i)), byte(id>>(32+8*i))
		if ch == 0 && n == 0 {
			continue
		}
		if n != width || size != i*int(width)/8 {
			return 0, "", nil, errors.New("PowerVR wide channels must be contiguous and have equal widths")
		}
		var mask byte
		switch ch {
		case 'r':
			mask = 1
		case 'g':
			mask = 2
		case 'b':
			mask = 4
		case 'a':
			mask = 8
		case 'l':
			mask = 7
		case 'x': // padding
		default:
			return 0, "", nil, fmt.Errorf("unsupported PowerVR channel %q", ch)
		}
		if mask&assigned != 0 {
			return 0, "", nil, errors.New("duplicate PowerVR color or alpha channel")
		}
		assigned |= mask
		fmt.Fprintf(&name, "%c%d", ch, n)
		size += int(width) / 8
	}
	if assigned == 0 {
		return 0, "", nil, errors.New("missing PowerVR color or alpha channels")
	}
	return size, name.String() + suffix, color.NRGBA64Model, nil
}

// Map the file's component order to RGBA. Absent RGB channels are zero,
// absent alpha is one, and luminance supplies all three color channels.
func wideRGBA[T uint16 | float32](channels uint32, src [4]T, one T) [4]T {
	dst := [4]T{3: one}
	for i := 0; channels != 0; i++ {
		switch byte(channels) {
		case 'r':
			dst[0] = src[i]
		case 'g':
			dst[1] = src[i]
		case 'b':
			dst[2] = src[i]
		case 'a':
			dst[3] = src[i]
		case 'l':
			dst[0], dst[1], dst[2] = src[i], src[i], src[i]
		}
		channels >>= 8
	}
	return dst
}

func widePosition(h powerHeader, x, y int, flipX, flipY bool) (int, int) {
	if flipX {
		x = h.width - 1 - x
	}
	if flipY {
		y = h.height - 1 - y
	}
	return x, y
}

func decodeWidePower(h powerHeader, data []byte, flipX, flipY bool) (image.Image, error) {
	if h.channelType == powerFloat {
		// Own the original samples just as image.NRGBA64 owns its pixels.
		return &FloatImage{header: h, data: bytes.Clone(data), flipX: flipX, flipY: flipY}, nil
	}
	if _, err := imagelimit.Bytes(h.width, h.height, 8); err != nil {
		return nil, err
	}
	out := image.NewNRGBA64(image.Rect(0, 0, h.width, h.height))
	for y := range h.height {
		for x := range h.width {
			var words [4]uint16
			for i := range h.bytesPerPixel / 2 {
				words[i] = h.order.Uint16(data[2*i:])
			}
			rgba := wideRGBA(uint32(h.id), words, uint16(65535))
			if h.premultiplied {
				rgba = unassociatePower16(rgba, h.srgb)
			}
			dx, dy := widePosition(h, x, y, flipX, flipY)
			out.SetNRGBA64(dx, dy, color.NRGBA64{R: rgba[0], G: rgba[1], B: rgba[2], A: rgba[3]})
			data = data[h.bytesPerPixel:]
		}
	}
	return out, nil
}

func powerSRGBToLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func unassociatePower16(rgba [4]uint16, srgb bool) [4]uint16 {
	a := uint64(rgba[3])
	if a == 0 {
		return [4]uint16{}
	}
	if a == 65535 {
		return rgba
	}
	for i, v := range rgba[:3] {
		if !srgb {
			rgba[i] = uint16(min(65535, (uint64(v)*65535+a/2)/a))
			continue
		}
		linear := min(1, powerSRGBToLinear(float64(v)/65535)*65535/float64(a))
		encoded := linear * 12.92
		if linear > 0.0031308 {
			encoded = 1.055*math.Pow(linear, 1/2.4) - 0.055
		}
		rgba[i] = uint16(math.Round(encoded * 65535))
	}
	return rgba
}

// FloatImage retains native PowerVR binary16 or binary32 samples. Its
// image.Image view uses the library's luminance tone mapping and sRGB preview.
type FloatImage struct {
	header       powerHeader
	data         []byte
	flipX, flipY bool
}

func (p *FloatImage) Bounds() image.Rectangle {
	return image.Rect(0, 0, p.header.width, p.header.height)
}
func (p *FloatImage) ColorModel() color.Model { return color.NRGBA64Model }

// NativeRGBAFloat32At returns stored samples in RGBA order, preserving the
// file's color space and alpha association. Missing alpha is one.
func (p *FloatImage) NativeRGBAFloat32At(x, y int) (r, g, b, a float32) {
	if !image.Pt(x, y).In(p.Bounds()) {
		return
	}
	h := p.header
	x, y = widePosition(h, x, y, p.flipX, p.flipY)
	data := p.data[(y*h.width+x)*h.bytesPerPixel:]
	var channels [4]float32
	if byte(h.id>>32) == 16 {
		for i := range h.bytesPerPixel / 2 {
			channels[i] = texturebc.HalfToFloat32(h.order.Uint16(data[2*i:]))
		}
	} else {
		for i := range h.bytesPerPixel / 4 {
			channels[i] = math.Float32frombits(h.order.Uint32(data[4*i:]))
		}
	}
	rgba := wideRGBA(uint32(h.id), channels, float32(1))
	return rgba[0], rgba[1], rgba[2], rgba[3]
}

func (p *FloatImage) linearSample(x, y int) (r, g, b, a float32) {
	r, g, b, a = p.NativeRGBAFloat32At(x, y)
	if p.header.srgb {
		r = float32(powerSRGBToLinear(float64(r)))
		g = float32(powerSRGBToLinear(float64(g)))
		b = float32(powerSRGBToLinear(float64(b)))
	}
	return
}

// RGBAFloat32At returns straight scene-linear RGBA for HDR processing.
func (p *FloatImage) RGBAFloat32At(x, y int) (r, g, b, a float32) {
	r, g, b, a = p.linearSample(x, y)
	if p.header.premultiplied && a != 1 {
		if a <= 0 || math.IsInf(float64(a), 0) || math.IsNaN(float64(a)) {
			return 0, 0, 0, a
		}
		r, g, b = r/a, g/a, b/a
	}
	return
}

// PremultipliedRGBAFloat32At returns associated scene-linear RGBA for HDR export.
func (p *FloatImage) PremultipliedRGBAFloat32At(x, y int) (r, g, b, a float32) {
	r, g, b, a = p.linearSample(x, y)
	if !p.header.premultiplied && a != 1 {
		r, g, b = r*a, g*a, b*a
	}
	return
}

func (p *FloatImage) At(x, y int) color.Color {
	r, g, b, a := p.linearSample(x, y)
	return texturebc.FloatPreview(r, g, b, a, p.header.premultiplied)
}
