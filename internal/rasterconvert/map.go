package rasterconvert

import (
	"context"
	"image/color"
	"math"
)

var bayer2 = [2][2]int{{0, 2}, {3, 1}}
var bayer4 = [4][4]int{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}

func nearest(r, g, b float64, palette []color.NRGBA) int {
	best := 0
	distance := math.Inf(1)
	for i, c := range palette {
		d := Distance(r, g, b, c)
		if d < distance {
			best, distance = i, d
		}
	}
	return best
}
func clamp(v float64) float64 { return math.Max(0, math.Min(255, math.Floor(v+0.5))) }

// Map uses at most two Float64 RGB diffusion rows. The left-to-right updates and
// 7/3/5/1 addition order match the full-frame Original work array exactly.
func Map(ctx context.Context, s Source, palette []color.NRGBA, dither string) ([]byte, error) {
	indices := make([]byte, s.Width*s.Height)
	var current, next []float64
	fill := func(row []float64, y int) error {
		if y >= s.Height {
			return nil
		}
		for x := 0; x < s.Width; x++ {
			c, e := s.Pixel(x, y)
			if e != nil {
				return e
			}
			row[x*3], row[x*3+1], row[x*3+2] = float64(c.R), float64(c.G), float64(c.B)
		}
		return nil
	}
	if dither == "floyd-steinberg" {
		current, next = make([]float64, s.Width*3), make([]float64, s.Width*3)
		if e := fill(current, 0); e != nil {
			return nil, e
		}
		if e := fill(next, 1); e != nil {
			return nil, e
		}
	}
	for y := 0; y < s.Height; y++ {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		for x := 0; x < s.Width; x++ {
			var rgb [3]float64
			if current != nil {
				copy(rgb[:], current[x*3:x*3+3])
			} else {
				c, e := s.Pixel(x, y)
				if e != nil {
					return nil, e
				}
				rgb = [3]float64{float64(c.R), float64(c.G), float64(c.B)}
			}
			if dither == "bayer2" || dither == "bayer4" {
				n, value := 2, bayer2[y%2][x%2]
				if dither == "bayer4" {
					n, value = 4, bayer4[y%4][x%4]
				}
				delta := ((float64(value)+0.5)/float64(n*n) - 0.5) * 48
				for c := range rgb {
					rgb[c] = clamp(rgb[c] + delta)
				}
			}
			selected := nearest(rgb[0], rgb[1], rgb[2], palette)
			indices[y*s.Width+x] = byte(selected)
			if current != nil {
				chosen := palette[selected]
				err := [3]float64{rgb[0] - float64(chosen.R), rgb[1] - float64(chosen.G), rgb[2] - float64(chosen.B)}
				spread := func(row []float64, nx int, weight float64) {
					if nx < 0 || nx >= s.Width {
						return
					}
					for c := 0; c < 3; c++ {
						row[nx*3+c] = row[nx*3+c] + err[c]*weight
					}
				}
				spread(current, x+1, 7.0/16)
				if y+1 < s.Height {
					spread(next, x-1, 3.0/16)
					spread(next, x, 5.0/16)
					spread(next, x+1, 1.0/16)
				}
			}
		}
		if current != nil {
			current, next = next, current
			if e := fill(next, y+2); e != nil {
				return nil, e
			}
		}
	}
	return indices, ctx.Err()
}
