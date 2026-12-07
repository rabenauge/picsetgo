package texturebc

import "math"

// Unpremultiply8 converts associated RGBA to straight samples. For sRGB
// colors the division by alpha takes place in linear light.
func Unpremultiply8(rgba [4]byte, srgb bool) [4]byte {
	a := int(rgba[3])
	if a == 0 {
		return [4]byte{}
	}
	if a == 255 {
		return rgba
	}
	for c, value := range rgba[:3] {
		if !srgb {
			rgba[c] = byte(min(255, (int(value)*255+a/2)/a))
			continue
		}
		v := float64(value) / 255
		if v <= 0.04045 {
			v /= 12.92
		} else {
			v = math.Pow((v+0.055)/1.055, 2.4)
		}
		v = min(v*255/float64(a), 1)
		if v <= 0.0031308 {
			v *= 12.92
		} else {
			v = 1.055*math.Pow(v, 1/2.4) - 0.055
		}
		rgba[c] = byte(math.Round(v * 255))
	}
	return rgba
}
