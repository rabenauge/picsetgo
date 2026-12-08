// Planar assembly and the D50 Lab conversion are adapted from go-images/psd.
// Copyright (c) 2026, go-images. See docs/licenses/go-images-psd-LICENSE.
package psd

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/rabenauge/picsetgo/internal/texturebc"
)

// Color mode identifiers in the Photoshop file header.
const (
	modeBitmap       = 0
	modeGrayscale    = 1
	modeIndexed      = 2
	modeRGB          = 3
	modeCMYK         = 4
	modeMultichannel = 7
	modeDuotone      = 8
	modeLab          = 9
)

// The container reader validates the mode/depth combination and budgets the
// source planes and output together before reading the composite.
func modelFor(h header, palette color.Palette, alpha bool) color.Model {
	switch {
	case h.depth == 32:
		return color.NRGBA64Model
	case h.mode == modeBitmap:
		return color.GrayModel
	case h.mode == modeIndexed && !alpha:
		return palette
	case !alpha && (h.mode == modeGrayscale || h.mode == modeDuotone):
		if h.depth == 16 {
			return color.Gray16Model
		}
		return color.GrayModel
	case !alpha && h.mode == modeCMYK && h.depth == 8:
		return color.CMYKModel
	case h.depth == 16:
		return color.NRGBA64Model
	default:
		return color.NRGBAModel
	}
}

// render takes ownership of the decompressed planes. An explicitly identified
// transparency plane, when present, follows the color planes.
func render(h header, planes [][]byte, palette color.Palette, alpha bool) (image.Image, []string, error) {
	rect := image.Rect(0, 0, h.width, h.height)
	if h.ctx != nil && h.ctx.Err() != nil {
		return nil, nil, h.ctx.Err()
	}
	if h.depth == 32 {
		img := &FloatImage{rect: rect, r: planes[0], g: planes[0], b: planes[0]}
		n := 1
		if h.mode == modeRGB {
			img.g, img.b, n = planes[1], planes[2], 3
		}
		if alpha {
			img.a = planes[n]
		}
		return img, []string{"Photoshop HDR image.Image output is a 16-bit Reinhard-tonemapped sRGB preview assuming linear Rec.709 primaries. Native float32 samples are available."}, nil
	}
	var warnings []string
	switch h.mode {
	case modeDuotone:
		warnings = append(warnings, "Duotone preview uses the grayscale plate. Ink colors and tone curves are omitted.")
	case modeCMYK:
		warnings = append(warnings, "CMYK display uses a simple ink approximation without color profile conversion.")
	}
	// Check cancellation between scanlines even when decompression finished.
	rows := func(write func(y, start, end int)) error {
		for y := range h.height {
			if h.ctx != nil && h.ctx.Err() != nil {
				return h.ctx.Err()
			}
			write(y, y*h.width, (y+1)*h.width)
		}
		return nil
	}
	switch h.mode {
	case modeBitmap:
		img := image.NewGray(rect)
		err := rows(func(y, start, end int) {
			row := planes[0][y*((h.width+7)/8):]
			for x := range img.Pix[start:end] {
				bit := row[x/8] >> (7 - uint(x%8)) & 1
				img.Pix[start+x] = (1 - bit) * 255
			}
		})
		return img, warnings, err
	case modeGrayscale, modeDuotone:
		if !alpha {
			if h.depth == 16 {
				return &image.Gray16{Pix: planes[0], Stride: h.width * 2, Rect: rect}, warnings, nil
			}
			return &image.Gray{Pix: planes[0], Stride: h.width, Rect: rect}, warnings, nil
		}
	case modeIndexed:
		if len(palette) != 256 {
			return nil, nil, fmt.Errorf("Photoshop indexed image requires 256 palette entries")
		}
		if !alpha {
			return &image.Paletted{Pix: planes[0], Stride: h.width, Rect: rect, Palette: palette}, warnings, nil
		}
		var colors [256]color.NRGBA
		for i, entry := range palette {
			colors[i] = color.NRGBAModel.Convert(entry).(color.NRGBA)
		}
		img := image.NewNRGBA(rect)
		err := rows(func(_, start, end int) {
			for i := start; i < end; i++ {
				c := colors[planes[0][i]]
				a := byte((uint16(c.A)*uint16(planes[1][i]) + 127) / 255)
				at := img.Pix[4*i : 4*i+4]
				at[0], at[1], at[2], at[3] = c.R, c.G, c.B, a
			}
		})
		return img, warnings, err
	case modeRGB:
		if !alpha && h.depth == 8 {
			img := image.NewNRGBA(rect)
			err := rows(func(_, start, end int) {
				r, g, b := planes[0][start:end], planes[1][start:end], planes[2][start:end]
				dst := img.Pix[4*start : 4*end]
				for x, red := range r {
					pixel := dst[4*x:][:4]
					pixel[0], pixel[1], pixel[2], pixel[3] = red, g[x], b[x], 255
				}
			})
			return img, warnings, err
		}
		if !alpha && h.depth == 16 {
			img := image.NewNRGBA64(rect)
			err := rows(func(_, start, end int) {
				r, g, b := planes[0][2*start:2*end], planes[1][2*start:2*end], planes[2][2*start:2*end]
				dst := img.Pix[8*start : 8*end]
				for i := 0; i < len(r); i += 2 {
					// PSD and NRGBA64 both store samples most significant byte first.
					pixel := dst[4*i:][:8]
					copy(pixel[0:2], r[i:i+2])
					copy(pixel[2:4], g[i:i+2])
					copy(pixel[4:6], b[i:i+2])
					pixel[6], pixel[7] = 255, 255
				}
			})
			return img, warnings, err
		}
	case modeCMYK:
		if !alpha && h.depth == 8 {
			img := image.NewCMYK(rect)
			err := rows(func(_, start, end int) {
				for i := start; i < end; i++ {
					at := img.Pix[4*i : 4*i+4]
					at[0], at[1], at[2], at[3] = ^planes[0][i], ^planes[1][i], ^planes[2][i], ^planes[3][i]
				}
			})
			return img, warnings, err
		}
	}
	var alphaPlane []byte
	if alpha {
		n, err := colorChannels(h)
		if err != nil {
			return nil, nil, err
		}
		alphaPlane = planes[n]
	}
	rgba := func(i int) (r, g, b, a uint32) {
		a = 65535
		if alpha {
			a = sample16(alphaPlane, i, h.depth)
		}
		r = sample16(planes[0], i, h.depth)
		if h.mode == modeGrayscale || h.mode == modeDuotone {
			g, b = r, r
		} else {
			g, b = sample16(planes[1], i, h.depth), sample16(planes[2], i, h.depth)
		}
		switch h.mode {
		case modeGrayscale, modeRGB:
			if a != 65535 && a != 0 {
				r, g, b = removeWhite(r, a), removeWhite(g, a), removeWhite(b, a)
			}
		case modeCMYK:
			// PSD stores the complement of each ink amount.
			k := sample16(planes[3], i, h.depth)
			r, g, b = (r*k+32767)/65535, (g*k+32767)/65535, (b*k+32767)/65535
		case modeLab:
			r, g, b = labToSRGB(r, g, b, h.depth)
		}
		return
	}
	if h.depth == 16 {
		img := image.NewNRGBA64(rect)
		err := rows(func(_, start, end int) {
			for i := start; i < end; i++ {
				r, g, b, a := rgba(i)
				at := img.Pix[8*i : 8*i+8]
				binary.BigEndian.PutUint16(at, uint16(r))
				binary.BigEndian.PutUint16(at[2:], uint16(g))
				binary.BigEndian.PutUint16(at[4:], uint16(b))
				binary.BigEndian.PutUint16(at[6:], uint16(a))
			}
		})
		return img, warnings, err
	}
	img := image.NewNRGBA(rect)
	err := rows(func(_, start, end int) {
		for i := start; i < end; i++ {
			r, g, b, a := rgba(i)
			at := img.Pix[4*i : 4*i+4]
			at[0], at[1], at[2], at[3] = byte((r+128)/257), byte((g+128)/257), byte((b+128)/257), byte(a/257)
		}
	})
	return img, warnings, err
}

func sample16(plane []byte, i, depth int) uint32 {
	if depth == 16 {
		return uint32(binary.BigEndian.Uint16(plane[2*i:]))
	}
	return uint32(plane[i]) * 257
}

// Photoshop stores RGB and grayscale merged over white. Only an explicitly
// signalled alpha plane is eligible for unmatting. At zero coverage, callers
// retain the stored color because the original foreground is indeterminate.
func removeWhite(v, a uint32) uint32 {
	white := 65535 - a
	if v <= white {
		return 0
	}
	return ((v-white)*65535 + a/2) / a
}

// labToSRGB adapts go-images/psd's D50 Lab conversion. The output remains
// 16-bit throughout, including after the Bradford adaptation to sRGB D65.
func labToSRGB(l, a, b uint32, depth int) (uint32, uint32, uint32) {
	fy := (float64(l)*100/65535 + 16) / 116
	chroma := func(v uint32) float64 {
		if depth == 16 {
			return (float64(v) - 32768) / 256
		}
		return float64(v)/257 - 128
	}
	inverse := func(t float64) float64 {
		const delta = 6.0 / 29
		if t > delta {
			return t * t * t
		}
		return 3 * delta * delta * (t - 4.0/29)
	}
	x, y, z := 0.96422*inverse(fy+chroma(a)/500), inverse(fy), 0.82521*inverse(fy-chroma(b)/200)
	gamma := func(v float64) uint32 {
		v = min(max(v, 0), 1)
		if v <= 0.0031308 {
			v *= 12.92
		} else {
			v = 1.055*math.Pow(v, 1/2.4) - 0.055
		}
		return uint32(math.Round(v * 65535))
	}
	return gamma(3.1338561*x - 1.6168667*y - 0.4906146*z),
		gamma(-0.9787684*x + 1.9161415*y + 0.0334540*z),
		gamma(0.0719453*x - 0.2289914*y + 1.4052427*z)
}

// FloatImage holds the original big-endian float32 planes of a Photoshop RGB
// or grayscale composite. Its image.Image view is a 16-bit SDR preview.
type FloatImage struct {
	rect       image.Rectangle
	r, g, b, a []byte
}

func (p *FloatImage) Bounds() image.Rectangle { return p.rect }
func (p *FloatImage) ColorModel() color.Model { return color.NRGBA64Model }

// NativeRGBAFloat32At returns stored (white-matted where applicable) color
// and alpha samples, including negative values, infinities and NaNs.
// Missing alpha is 1. Coordinates outside Bounds yield transparent black.
func (p *FloatImage) NativeRGBAFloat32At(x, y int) (r, g, b, a float32) {
	if !image.Pt(x, y).In(p.rect) {
		return
	}
	i := 4 * (y*p.rect.Dx() + x)
	sample := func(plane []byte) float32 {
		return math.Float32frombits(binary.BigEndian.Uint32(plane[i:]))
	}
	r, g, b, a = sample(p.r), sample(p.g), sample(p.b), 1
	if p.a != nil {
		a = sample(p.a)
	}
	return
}

// RGBAFloat32At returns straight scene-linear color for HDR processing.
// For a fully transparent pixel it retains the stored color.
func (p *FloatImage) RGBAFloat32At(x, y int) (r, g, b, a float32) {
	r, g, b, a = p.NativeRGBAFloat32At(x, y)
	if a > 0 && a < 1 {
		unmatte := func(v float32) float32 {
			return float32(1 + (float64(v)-1)/float64(a))
		}
		r, g, b = unmatte(r), unmatte(g), unmatte(b)
	}
	return
}

// PremultipliedRGBAFloat32At supplies associated scene-linear samples to the
// OpenEXR and Radiance encoders. Remove the matte in associated space to avoid
// overflow when dividing bright HDR samples by very small alpha.
func (p *FloatImage) PremultipliedRGBAFloat32At(x, y int) (r, g, b, a float32) {
	r, g, b, a = p.NativeRGBAFloat32At(x, y)
	if !(a > 0) || math.IsInf(float64(a), 0) {
		return 0, 0, 0, 0
	}
	if a >= 1 {
		return r, g, b, 1
	}
	associated := func(v float32) float32 {
		return float32((float64(v) - 1) + float64(a))
	}
	return associated(r), associated(g), associated(b), a
}

func (p *FloatImage) At(x, y int) color.Color {
	r, g, b, a := p.PremultipliedRGBAFloat32At(x, y)
	return texturebc.FloatPreview(r, g, b, a, true)
}
