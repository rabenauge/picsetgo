package jpeg

import (
	"image"
	"math"

	"github.com/rabenauge/picsetgo/metadata"
)

// UltraHDRImage retains both decoded JPEGs. At shows the original base
// rendition. Linear samples are reconstructed on demand at full headroom.
type UltraHDRImage struct {
	image.Image
	GainMap    image.Image
	Parameters metadata.GainMapMetadata
}

// RGBAFloat32At returns linear RGB relative to SDR white. It assumes an sRGB
// transfer curve and matching primaries, without applying ICC transforms.
func (p *UltraHDRImage) RGBAFloat32At(x, y int) (r, g, b, a float32) {
	rect := p.Bounds()
	if !image.Pt(x, y).In(rect) {
		return
	}
	base := sample(p.Image, x, y)
	m := &p.Parameters
	var gain [3]float64
	if !m.BaseRenditionIsHDR {
		gain = p.gainAt(x-rect.Min.X, y-rect.Min.Y, rect.Size())
	}
	for i, c := range base {
		v := c / 12.92
		if c > 0.04045 {
			v = math.Pow((c+0.055)/1.055, 2.4)
		}
		if !m.BaseRenditionIsHDR {
			t := math.Pow(gain[i], 1/m.Gamma[i])
			stops := (1-t)*m.GainMapMin[i] + t*m.GainMapMax[i]
			v = (v+m.OffsetSDR[i])*math.Exp2(stops) - m.OffsetHDR[i]
		}
		base[i] = max(0, v)
	}
	return float32(base[0]), float32(base[1]), float32(base[2]), 1
}

// PremultipliedRGBAFloat32At exposes the opaque HDR rendition to HDR encoders.
func (p *UltraHDRImage) PremultipliedRGBAFloat32At(x, y int) (r, g, b, a float32) {
	return p.RGBAFloat32At(x, y)
}

func sample(img image.Image, x, y int) [3]float64 {
	r, g, b, _ := img.At(x, y).RGBA()
	return [3]float64{float64(r) / 65535, float64(g) / 65535, float64(b) / 65535}
}

// Interpolate encoded gains at pixel centers before applying inverse gamma.
func (p *UltraHDRImage) gainAt(x, y int, size image.Point) [3]float64 {
	im := p.GainMap
	rect := im.Bounds()
	if rect.Size() == size {
		return sample(im, x+rect.Min.X, y+rect.Min.Y)
	}
	axis := func(i, n, m int) (int, int, float64) {
		pos := max(0, (float64(i)+0.5)*float64(m)/float64(n)-0.5)
		return int(pos), min(int(pos)+1, m-1), pos - float64(int(pos))
	}
	x0, x1, tx := axis(x, size.X, rect.Dx())
	y0, y1, ty := axis(y, size.Y, rect.Dy())
	row := func(y int) [3]float64 {
		a := sample(im, x0+rect.Min.X, y+rect.Min.Y)
		b := sample(im, x1+rect.Min.X, y+rect.Min.Y)
		for i := range a {
			a[i] += (b[i] - a[i]) * tx
		}
		return a
	}
	a, b := row(y0), row(y1)
	for i := range a {
		a[i] += (b[i] - a[i]) * ty
	}
	return a
}
