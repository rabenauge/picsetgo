package iff

import (
	"image/color"

	"github.com/rabenauge/picsetgo/internal/iffdata"
)

func applyDiscreteRange(d *iffdata.DiscreteRange, pal color.Palette, low, size, offset int) {
	var cells [256]color.RGBA
	for _, c := range d.Colors {
		cells[int(c.Cell)-low] = c.RGB
	}
	for _, reg := range d.Registers {
		cells[int(reg.Cell)-low] = rgbaAt(pal, int(reg.Index))
	}

	// Walk one full turn starting at a defined cell. Fill each gap from
	// its two endpoints, including gaps that cross the end of the wheel.
	start := int(d.Registers[0].Cell) - low
	left := start
	for right := start + 1; right <= start+size; right++ {
		b := cells[right%size]
		if b.A == 0 {
			continue
		}
		a := cells[left%size]
		for i := left + 1; i < right; i++ {
			blend := func(x, y byte) byte {
				return byte((int(x)*(right-i) + int(y)*(i-left)) / (right - left))
			}
			cells[i%size] = color.RGBA{R: blend(a.R, b.R), G: blend(a.G, b.G), B: blend(a.B, b.B), A: 255}
		}
		left = right
	}
	for _, reg := range d.Registers {
		pal[reg.Index] = cells[(int(reg.Cell)-low+offset)%size]
	}
}
