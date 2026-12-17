// Package iffdata parses IFF graphics declarations independently of pixel decoding.
package iffdata

import (
	"encoding/binary"
	"image/color"
)

// Cycle retains the native flags and timing for a single color range.
type Cycle struct {
	CCRT            *CCRTTiming
	DRNG            *DiscreteRange
	Rate, Flags     uint16
	Low, High       byte
	Active, Reverse bool
}

// Interval returns the exact step duration in seconds as ticks and ticks
// per second. A zero pair means the cycle has no usable timing.
func (c Cycle) Interval() (uint64, uint32) {
	if t := c.CCRT; t != nil {
		if t.Seconds < 0 || t.Microseconds < 0 || t.IntervalMicros() == 0 {
			return 0, 0
		}
		return uint64(t.IntervalMicros()), 1_000_000
	}
	if c.Rate == 0 || c.DRNG != nil && int16(c.Rate) < 0 {
		return 0, 0
	}
	// 16384 denotes one step per 1/60 s.
	num, den := uint32(16384), 60*uint32(c.Rate)
	a, b := num, den
	for b != 0 {
		a, b = b, a%b
	}
	return uint64(num / a), den / a
}

// ParseCycle returns false for a truncated or unrecognized chunk. Inactive
// declarations remain available for inspection and native export.
func ParseCycle(id string, chunk []byte) (Cycle, bool) {
	switch id {
	case "CRNG":
		if len(chunk) >= 8 {
			return parseCRNG(chunk), true
		}
	case "CCRT":
		if len(chunk) >= 14 {
			return parseCCRT(chunk), true
		}
	case "DRNG":
		return parseDRNG(chunk)
	}
	return Cycle{}, false
}

func parseCRNG(chunk []byte) Cycle {
	rate := binary.BigEndian.Uint16(chunk[2:4])
	flags := binary.BigEndian.Uint16(chunk[4:6])
	return Cycle{
		Rate:    rate,
		Flags:   flags,
		Low:     chunk[6],
		High:    chunk[7],
		Active:  flags&1 != 0 && rate > 36,
		Reverse: flags&2 != 0,
	}
}

type CCRTTiming struct {
	Direction             int16
	Seconds, Microseconds int32
}

func (t *CCRTTiming) IntervalMicros() int64 {
	return int64(t.Seconds)*1_000_000 + int64(t.Microseconds)
}

func parseCCRT(chunk []byte) Cycle {
	timing := &CCRTTiming{
		Direction:    int16(binary.BigEndian.Uint16(chunk[:2])),
		Seconds:      int32(binary.BigEndian.Uint32(chunk[4:8])),
		Microseconds: int32(binary.BigEndian.Uint32(chunk[8:12])),
	}
	micros := timing.IntervalMicros()
	return Cycle{
		Low: chunk[2], High: chunk[3], CCRT: timing,
		Active: (timing.Direction == 1 || timing.Direction == -1) && timing.Seconds >= 0 && timing.Microseconds >= 0 && micros > 0,
		// Graphicraft forward plays 1, 2, 3 at a fixed pixel, the same
		// rotation as Deluxe Paint's CRNG reverse flag.
		Reverse: timing.Direction == 1,
	}
}

// Deluxe Paint IV assigns true colors and palette registers to cells on a
// virtual color wheel. Only the register cells write back to the palette.
type DiscreteRange struct {
	Colors      []DRNGColor
	Registers   []DRNGRegister
	MaxRegister byte
}

type DRNGColor struct {
	Cell byte
	RGB  color.RGBA
}

type DRNGRegister struct{ Cell, Index byte }

func parseDRNG(chunk []byte) (Cycle, bool) {
	if len(chunk) < 8 {
		return Cycle{}, false
	}
	ntrue, nregs := int(chunk[6]), int(chunk[7])
	if len(chunk) < 8+4*ntrue+2*nregs {
		return Cycle{}, false
	}
	low, high := chunk[0], chunk[1]
	rate := binary.BigEndian.Uint16(chunk[2:4])
	flags := binary.BigEndian.Uint16(chunk[4:6])
	d := &DiscreteRange{Colors: make([]DRNGColor, ntrue), Registers: make([]DRNGRegister, nregs)}
	r := Cycle{
		Low: low, High: high, Rate: rate, Flags: flags, DRNG: d,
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
	for i := range d.Colors {
		checkCell(p[0])
		d.Colors[i] = DRNGColor{p[0], color.RGBA{R: p[1], G: p[2], B: p[3], A: 255}}
		p = p[4:]
	}
	for i := range d.Registers {
		checkCell(p[0])
		d.Registers[i] = DRNGRegister{p[0], p[1]}
		d.MaxRegister = max(d.MaxRegister, p[1])
		p = p[2:]
	}
	return r, true
}
