package dds

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"

	"github.com/rabenauge/picsetgo/internal/texturebc"
)

func floatDXGI(id uint32) (dxgiPixelFormat, bool) {
	f := dxgiPixelFormat{model: color.NRGBA64Model, decode: decodeDXGIFloat}
	switch id {
	case 2:
		f.name, f.bytes = "R32G32B32A32_FLOAT", 16
	case 6:
		f.name, f.bytes = "R32G32B32_FLOAT", 12
	case 10:
		f.name, f.bytes = "R16G16B16A16_FLOAT", 8
	case 16:
		f.name, f.bytes = "R32G32_FLOAT", 8
	case 26:
		f.name, f.bytes = "R11G11B10_FLOAT", 4
	case 34:
		f.name, f.bytes = "R16G16_FLOAT", 4
	case 41:
		f.name, f.bytes = "R32_FLOAT", 4
	case 54:
		f.name, f.bytes = "R16_FLOAT", 2
	case 67:
		f.name, f.bytes = "R9G9B9E5_SHAREDEXP", 4
	default:
		return dxgiPixelFormat{}, false
	}
	return f, true
}

// DXGIFloatImage retains tightly packed, little-endian floating-point texels
// in their original DXGI format. Pix owns the native bytes, including any
// unused alpha in textures declared opaque. The image.Image view is a 16-bit
// SDR preview using the same luminance tone mapping as BC6H.
type DXGIFloatImage struct {
	Pix               []byte
	Rect              image.Rectangle
	format, alphaMode uint32
	texelBytes        int
}

func decodeDXGIFloat(src *surfaceData, mip mipSurface, id, alphaMode uint32) (image.Image, error) {
	f, _ := floatDXGI(id)
	p := &DXGIFloatImage{
		Rect:   image.Rect(0, 0, mip.Width, mip.Height),
		format: id, alphaMode: alphaMode, texelBytes: f.bytes,
	}
	err := readTexelRows(src, mip, f.bytes, func(start int, pixels []byte) {
		if p.Pix == nil {
			p.Pix = make([]byte, mip.Width*mip.Height*f.bytes)
		}
		copy(p.Pix[start*f.bytes:], pixels)
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (p *DXGIFloatImage) Bounds() image.Rectangle { return p.Rect }
func (p *DXGIFloatImage) ColorModel() color.Model { return color.NRGBA64Model }

func (p *DXGIFloatImage) sample(x, y int) (r, g, b, a float32) {
	if !image.Pt(x, y).In(p.Rect) {
		return
	}
	i := ((y-p.Rect.Min.Y)*p.Rect.Dx() + x - p.Rect.Min.X) * p.texelBytes
	texel := p.Pix[i : i+p.texelBytes]
	channels := [4]float32{0, 0, 0, 1}
	switch p.format {
	case 2, 6, 16, 41:
		for c := range len(texel) / 4 {
			channels[c] = math.Float32frombits(binary.LittleEndian.Uint32(texel[c*4:]))
		}
	case 10, 34, 54:
		for c := range len(texel) / 2 {
			channels[c] = texturebc.HalfToFloat32(binary.LittleEndian.Uint16(texel[c*2:]))
		}
	case 26:
		v := binary.LittleEndian.Uint32(texel)
		// All three unsigned components have the binary16 exponent and bias.
		// Zero-extend each fraction to binary16's ten fraction bits.
		channels[0] = texturebc.HalfToFloat32(uint16(v&0x7ff) << 4)
		channels[1] = texturebc.HalfToFloat32(uint16((v>>11)&0x7ff) << 4)
		channels[2] = texturebc.HalfToFloat32(uint16(v>>22) << 5)
	case 67:
		v := binary.LittleEndian.Uint32(texel)
		// Bias 15 and nine fractional bits give a combined offset of 24.
		// This format has no implicit leading bit.
		scale := float32(math.Ldexp(1, int(v>>27)-24))
		channels[0] = float32(v&511) * scale
		channels[1] = float32((v>>9)&511) * scale
		channels[2] = float32((v>>18)&511) * scale
	}
	if p.alphaMode == 3 {
		channels[3] = 1
	}
	return channels[0], channels[1], channels[2], channels[3]
}

// RGBAFloat32At returns straight scene-linear color. Premultiplied samples
// with zero alpha map to transparent black. Missing RGB channels are zero,
// missing alpha is one, and coordinates outside Bounds return all zeroes.
func (p *DXGIFloatImage) RGBAFloat32At(x, y int) (r, g, b, a float32) {
	r, g, b, a = p.sample(x, y)
	if p.alphaMode == 2 && a != 1 {
		if a == 0 {
			return 0, 0, 0, a
		}
		r, g, b = r/a, g/a, b/a
	}
	return
}

// PremultipliedRGBAFloat32At returns scene-linear color associated with alpha.
// Textures stored premultiplied retain their original associated samples.
func (p *DXGIFloatImage) PremultipliedRGBAFloat32At(x, y int) (r, g, b, a float32) {
	r, g, b, a = p.sample(x, y)
	if p.alphaMode != 2 && a != 1 {
		r, g, b = r*a, g*a, b*a
	}
	return
}

func (p *DXGIFloatImage) At(x, y int) color.Color {
	r, g, b, a := p.sample(x, y)
	return texturebc.FloatPreview(r, g, b, a, p.alphaMode == 2)
}
