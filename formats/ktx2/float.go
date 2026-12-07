package ktx2

import (
	"image/color"
	"math"

	"github.com/rabenauge/picsetgo/internal/texturebc"
)

// FloatImage retains native BC6H texture samples as IEEE 754 binary16 bits.
// Pix holds interleaved RGB. Alpha holds samples selected by KTXswizzle and
// is nil for opaque images. At provides a tone-mapped SDR preview.
type FloatImage struct {
	texturebc.FloatImage
	Alpha []uint16
}

// RGBAFloat32At returns the native samples, with alpha 1 for opaque textures
// or transparent black outside Bounds.
func (p *FloatImage) RGBAFloat32At(x, y int) (r, g, b, a float32) {
	r, g, b, a = p.FloatImage.RGBAFloat32At(x, y)
	if a != 0 && p.Alpha != nil {
		a = p.alphaAt(x, y)
	}
	return
}

// PremultipliedRGBAFloat32At returns linear RGB associated with the swizzled
// alpha channel for HDR export. RGBAFloat32At exposes the straight samples.
func (p *FloatImage) PremultipliedRGBAFloat32At(x, y int) (r, g, b, a float32) {
	r, g, b, a = p.RGBAFloat32At(x, y)
	return r * a, g * a, b * a, a
}

func (p *FloatImage) At(x, y int) color.Color {
	pixel := p.FloatImage.At(x, y).(color.NRGBA64)
	if pixel.A != 0 && p.Alpha != nil {
		alpha := float64(p.alphaAt(x, y))
		if math.IsNaN(alpha) {
			alpha = 0
		}
		pixel.A = uint16(math.Round(max(0, min(1, alpha)) * 65535))
	}
	return pixel
}

func (p *FloatImage) alphaAt(x, y int) float32 {
	return texturebc.HalfToFloat32(p.Alpha[(y-p.Rect.Min.Y)*p.Rect.Dx()+x-p.Rect.Min.X])
}
