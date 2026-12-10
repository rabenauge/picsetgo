package radiance

import (
	"errors"
	"math"
)

// Radiance XYZE stores photometric XYZ. RGBE uses radiometric RGB.
const luminousEfficacy = 179

type chromaticities [8]float64
type matrix [3][3]float64

var (
	radiancePrimaries = chromaticities{.64, .33, .29, .60, .15, .06, 1.0 / 3, 1.0 / 3}
	srgbPrimaries     = chromaticities{.64, .33, .30, .60, .15, .06, .3127, .3290}
	radianceToXYZ, _  = radiancePrimaries.rgbToXYZ()
	srgbToXYZ, _      = srgbPrimaries.rgbToXYZ()
	xyzToSRGB, _      = srgbToXYZ.inverse()
	identity          = matrix{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}

	bradford           = matrix{{.8951, .2664, -.1614}, {-.7502, 1.7135, .0367}, {.0389, -.0685, 1.0296}}
	inverseBradford, _ = bradford.inverse()
)

func (m matrix) mul(n matrix) (out matrix) {
	for i := range out {
		for j := range out[i] {
			for k := range m[i] {
				out[i][j] += m[i][k] * n[k][j]
			}
		}
	}
	return
}

func (m matrix) apply(v [3]float64) [3]float64 {
	return [3]float64{
		m[0][0]*v[0] + m[0][1]*v[1] + m[0][2]*v[2],
		m[1][0]*v[0] + m[1][1]*v[1] + m[1][2]*v[2],
		m[2][0]*v[0] + m[2][1]*v[1] + m[2][2]*v[2],
	}
}

func (m matrix) inverse() (matrix, bool) {
	// The transposed cofactors form the adjugate.
	var adj matrix
	for i := range adj {
		for j := range adj[i] {
			a, b := (j+1)%3, (j+2)%3
			c, d := (i+1)%3, (i+2)%3
			adj[i][j] = m[a][c]*m[b][d] - m[a][d]*m[b][c]
		}
	}
	det := m[0][0]*adj[0][0] + m[0][1]*adj[1][0] + m[0][2]*adj[2][0]
	if det == 0 || !finite(det) {
		return matrix{}, false
	}
	for i := range adj {
		for j := range adj[i] {
			adj[i][j] /= det
			if !finite(adj[i][j]) {
				return matrix{}, false
			}
		}
	}
	return adj, true
}

func (p chromaticities) white() [3]float64 {
	x, y := p[6], p[7]
	return [3]float64{x / y, 1, (1 - x - y) / y}
}

func (p chromaticities) rgbToXYZ() (matrix, error) {
	if p[7] <= 0 || p[6] < 0 || p[6]+p[7] > 1 {
		return matrix{}, errors.New("radiance: invalid PRIMARIES white point")
	}
	m := matrix{
		{p[0], p[2], p[4]},
		{p[1], p[3], p[5]},
		{1 - p[0] - p[1], 1 - p[2] - p[3], 1 - p[4] - p[5]},
	}
	inverse, ok := m.inverse()
	if !ok {
		return matrix{}, errors.New("radiance: degenerate PRIMARIES")
	}
	gain := inverse.apply(p.white())
	for i := range m {
		for j := range m[i] {
			m[i][j] *= gain[j]
		}
	}
	if _, ok := m.inverse(); !ok {
		return matrix{}, errors.New("radiance: degenerate PRIMARIES")
	}
	return m, nil
}

func whiteBalance(from, to [3]float64) matrix {
	if from == to {
		return identity
	}
	from, to = bradford.apply(from), bradford.apply(to)
	gain := matrix{{to[0] / from[0], 0, 0}, {0, to[1] / from[1], 0}, {0, 0, to[2] / from[2]}}
	return inverseBradford.mul(gain).mul(bradford)
}

func (h header) toLinearSRGB() matrix {
	if h.Encoding == xyzeFormat {
		return xyzToSRGB.mul(whiteBalance(radiancePrimaries.white(), srgbPrimaries.white()))
	}
	if h.primaries == srgbPrimaries {
		return identity
	}
	return xyzToSRGB.mul(whiteBalance(h.primaries.white(), srgbPrimaries.white())).mul(h.rgbToXYZ)
}

func srgbToLinear(v float64) float64 {
	if v <= .04045 {
		return v / 12.92
	}
	return math.Pow((v+.055)/1.055, 2.4)
}

func previewSample(v float64) uint16 {
	v = min(v, 1)
	if v <= .0031308 {
		v *= 12.92
	} else {
		v = 1.055*math.Pow(v, 1/2.4) - .055
	}
	return uint16(math.Round(v * 65535))
}
