package c64bitmap

import (
	"image/color"
	"math"
)

type lab [3]float64

func dot(a, x, b, y, c, z float64) float64 { return float64(float64(a*x)+float64(b*y)) + float64(c*z) }
func linear(v uint8) float64 {
	x := float64(v) / 255
	if x <= .04045 {
		return x / 12.92
	}
	return math.Pow((x+.055)/1.055, 2.4)
}
func colorLab(c color.NRGBA) lab {
	r, g, b := linear(c.R), linear(c.G), linear(c.B)
	l := math.Cbrt(dot(.4122214708, r, .5363325363, g, .0514459929, b))
	m := math.Cbrt(dot(.2119034982, r, .6806995451, g, .1073969566, b))
	s := math.Cbrt(dot(.0883024619, r, .2817188376, g, .6299787005, b))
	return lab{dot(.2104542553, l, .793617785, m, -.0040720468, s), dot(1.9779984951, l, -2.428592205, m, .4505937099, s), dot(.0259040371, l, .7827717662, m, -.808675766, s)}
}
func labDistance(a, b lab) float64 {
	x, y, z := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return float64(float64(x*x)+float64(y*y)) + float64(z*z)
}

// rank is stable by native code at equal frequency and uses no heap allocation.
func rank(counts [16]int, includeZero bool) (order [16]byte, n int) {
	for code, count := range counts {
		if count == 0 && !includeZero {
			continue
		}
		at := n
		for at > 0 && count > counts[order[at-1]] {
			order[at] = order[at-1]
			at--
		}
		order[at] = byte(code)
		n++
	}
	return
}
