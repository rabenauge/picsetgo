// Package texturemip shares linear-light filtering between texture writers.
package texturemip

import (
	"image"
	"image/color"
	"math"
)

func SRGB8(v uint16) byte    { return linear16ToSRGB[v] }
func Linear16(v byte) uint16 { return srgbToLinear16[v] }

func StraightRGBA8(c color.Color) color.NRGBA {
	switch pixel := c.(type) {
	case *color.NRGBA:
		return *pixel
	case *color.NRGBA64:
		return StraightRGBA8(*pixel)
	case color.NRGBA64:
		return color.NRGBA{R: uint8(pixel.R >> 8), G: uint8(pixel.G >> 8), B: uint8(pixel.B >> 8), A: uint8(pixel.A >> 8)}
	default:
		return color.NRGBAModel.Convert(c).(color.NRGBA)
	}
}

// Generate filters count additional levels in linear light with premultiplied
// alpha. Set linear for sources that already contain linear samples.
func Generate(img image.Image, count int, linear bool) []*image.RGBA64 {
	bounds := img.Bounds()
	levels := make([]*image.RGBA64, count)
	var src image.RGBA64Image = linearMipSource{img, linear}
	width, height := bounds.Dx(), bounds.Dy()
	for i := range levels {
		width, height = max(1, width/2), max(1, height/2)
		level := image.NewRGBA64(image.Rect(0, 0, width, height))
		averageMip(level, src)
		levels[i] = level
		src = level
	}
	return levels
}

// Each destination texel covers a rectangle of equal area in the source.
// For an odd dimension 2n+1, pixel i covers [2i+i/n, 2i+2+(i+1)/n).
// Multiply the three overlap lengths by n to use exact integer weights.
func mipWeights(size, i int) []uint64 {
	if size == 1 {
		return []uint64{1}
	}
	if size%2 == 0 {
		return []uint64{1, 1}
	}
	n := size / 2
	return []uint64{uint64(n - i), uint64(n), uint64(i + 1)}
}

func averageMip(dst *image.RGBA64, src image.RGBA64Image) {
	bounds := src.Bounds()
	for y := range dst.Rect.Dy() {
		vertical := mipWeights(bounds.Dy(), y)
		for x := range dst.Rect.Dx() {
			var r, g, b, a, area uint64
			for dx, wx := range mipWeights(bounds.Dx(), x) {
				for dy, wy := range vertical {
					weight := wx * wy
					p := src.RGBA64At(bounds.Min.X+2*x+dx, bounds.Min.Y+2*y+dy)
					r += uint64(p.R) * weight
					g += uint64(p.G) * weight
					b += uint64(p.B) * weight
					a += uint64(p.A) * weight
					area += weight
				}
			}
			mean := func(sum uint64) uint16 { return uint16((sum + area/2) / area) }
			dst.SetRGBA64(x, y, color.RGBA64{R: mean(r), G: mean(g), B: mean(b), A: mean(a)})
		}
	}
}

// Filter in linear light with premultiplied alpha to avoid color bleeding
// from transparent pixels.
type linearMipSource struct {
	image.Image
	linear bool
}

func (src linearMipSource) ColorModel() color.Model { return color.RGBA64Model }
func (src linearMipSource) At(x, y int) color.Color { return src.RGBA64At(x, y) }

func (src linearMipSource) RGBA64At(x, y int) color.RGBA64 {
	pixel := StraightRGBA8(src.Image.At(x, y))
	alpha := uint32(pixel.A)
	premultiply := func(channel uint8) uint16 {
		value := srgbToLinear16[channel]
		if src.linear {
			value = uint16(channel) * 257
		}
		return uint16((uint32(value)*alpha + 127) / 255)
	}
	return color.RGBA64{
		R: premultiply(pixel.R), G: premultiply(pixel.G), B: premultiply(pixel.B),
		A: uint16(alpha * 257),
	}
}

// Pixel returns straight RGBA8 in the requested transfer function.
func Pixel(pixel color.RGBA64, linear bool) color.NRGBA {
	alpha := uint32(pixel.A)
	if alpha == 0 {
		return color.NRGBA{}
	}
	unpremultiply := func(channel uint16) uint8 {
		v := (uint32(channel)*65535 + alpha/2) / alpha
		if linear {
			return uint8((v + 128) / 257)
		}
		return linear16ToSRGB[v]
	}
	return color.NRGBA{
		R: unpremultiply(pixel.R), G: unpremultiply(pixel.G), B: unpremultiply(pixel.B),
		A: uint8((alpha + 128) / 257),
	}
}

// Linear converts a normalized sRGB channel to linear light.
func Linear(srgb float64) float64 {
	if srgb <= 0.04045 {
		return srgb / 12.92
	}
	return math.Pow((srgb+0.055)/1.055, 2.4)
}

var srgbToLinear16, linear16ToSRGB = func() ([256]uint16, [65536]uint8) {
	var forward [256]uint16
	var backward [65536]uint8
	var lower int
	for i := range forward {
		forward[i] = uint16(math.Round(Linear(float64(i)/255) * 65535))
		upper := len(backward)
		if i < 255 {
			// The encoded midpoint is where rounding selects the next byte.
			upper = int(math.Ceil(Linear((float64(i)+0.5)/255) * 65535))
		}
		for j := lower; j < upper; j++ {
			backward[j] = uint8(i)
		}
		lower = upper
	}
	return forward, backward
}()

// ReduceRGB builds the next level of a linear HDR RGB texture without
// tone mapping. Only the new level is retained by the returned sampler.
func ReduceRGB(width, height int, at func(int, int) [3]float32) func(int, int) [3]float32 {
	w, h := max(1, width/2), max(1, height/2)
	pixels := make([][3]float32, w*h)
	for y := range h {
		vertical := mipWeights(height, y)
		for x := range w {
			var sum [3]float64
			var total float64
			for dx, wx := range mipWeights(width, x) {
				for dy, wy := range vertical {
					weight := float64(wx * wy)
					p := at(2*x+dx, 2*y+dy)
					for j, v := range p {
						sum[j] += weight * float64(v)
					}
					total += weight
				}
			}
			for j, v := range sum {
				pixels[y*w+x][j] = float32(v / total)
			}
		}
	}
	return func(x, y int) [3]float32 { return pixels[y*w+x] }
}
