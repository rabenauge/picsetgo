package dds

import (
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo/internal/texturebc"
)

// FloatImage retains the native BC6H RGB samples as interleaved IEEE 754
// binary16 bits in row-major order. RGBAFloat32At expands them exactly.
//
// The image.Image view is a 16-bit SDR preview. It assumes linear sRGB/Rec.709
// primaries and uses luminance Reinhard tone mapping followed by the sRGB
// transfer function. Use Pix or RGBAFloat32At for HDR processing.
type FloatImage struct {
	Pix  []uint16
	Rect image.Rectangle
}

func (p *FloatImage) Bounds() image.Rectangle { return p.Rect }
func (p *FloatImage) ColorModel() color.Model { return color.NRGBA64Model }

// RGBAFloat32At returns opaque native RGB samples with alpha 1, or transparent
// black outside Bounds.
func (p *FloatImage) RGBAFloat32At(x, y int) (r, g, b, a float32) {
	return (*texturebc.FloatImage)(p).RGBAFloat32At(x, y)
}

// PremultipliedRGBAFloat32At returns the linear samples for HDR export.
// BC6H is opaque, so the RGB values are already associated with alpha.
func (p *FloatImage) PremultipliedRGBAFloat32At(x, y int) (r, g, b, a float32) {
	return p.RGBAFloat32At(x, y)
}

func (p *FloatImage) At(x, y int) color.Color {
	return (*texturebc.FloatImage)(p).At(x, y)
}
