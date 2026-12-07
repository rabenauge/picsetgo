package iff

import (
	"encoding/binary"
	"image/color"
)

// Deluxe Paint IV assigns true colors and palette registers to cells on a
// virtual color wheel. Only the register cells write back to the palette.
type discreteRange struct {
	colors      []drngColor
	registers   []drngRegister
	maxRegister byte
}

type drngColor struct {
	cell byte
	rgb  color.RGBA
}

type drngRegister struct{ cell, index byte }

func parseDRNG(chunk []byte) (colorRange, bool) {
	if len(chunk) < 8 {
		return colorRange{}, false
	}
	ntrue, nregs := int(chunk[6]), int(chunk[7])
	if len(chunk) < 8+4*ntrue+2*nregs {
		return colorRange{}, false
	}
	low, high := chunk[0], chunk[1]
	rate := binary.BigEndian.Uint16(chunk[2:4])
	flags := binary.BigEndian.Uint16(chunk[4:6])
	d := &discreteRange{colors: make([]drngColor, ntrue), registers: make([]drngRegister, nregs)}
	r := colorRange{
		period: cyclePeriod{100 * 16384, 60 * int64(rate)},
		Low:    low, High: high, Rate: rate, Flags: flags, drng: d,
		Active:  flags&1 != 0 && int16(rate) > 0 && high > low && nregs > 0 && nregs+ntrue >= 2,
		Reverse: flags&2 != 0,
	}
	var occupied [256]bool
	checkCell := func(cell byte) {
		if cell < low || cell > high || occupied[cell] {
			r.Active = false
		}
		occupied[cell] = true
	}
	p := chunk[8:]
	for i := range d.colors {
		checkCell(p[0])
		d.colors[i] = drngColor{p[0], color.RGBA{R: p[1], G: p[2], B: p[3], A: 255}}
		p = p[4:]
	}
	for i := range d.registers {
		checkCell(p[0])
		d.registers[i] = drngRegister{p[0], p[1]}
		d.maxRegister = max(d.maxRegister, p[1])
		p = p[2:]
	}
	return r, true
}

func (d *discreteRange) apply(pal color.Palette, low, size, offset int) {
	var cells [256]color.RGBA
	for _, c := range d.colors {
		cells[int(c.cell)-low] = c.rgb
	}
	for _, reg := range d.registers {
		cells[int(reg.cell)-low] = rgbaAt(pal, int(reg.index))
	}

	// Walk one full turn starting at a defined cell. Fill each gap from
	// its two endpoints, including gaps that cross the end of the wheel.
	start := int(d.registers[0].cell) - low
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
	for _, reg := range d.registers {
		pal[reg.index] = cells[(int(reg.cell)-low+offset)%size]
	}
}
