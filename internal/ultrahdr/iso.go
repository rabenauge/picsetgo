package ultrahdr

import (
	"encoding/binary"
	"strconv"

	"github.com/rabenauge/picsetgo/metadata"
)

const ISOHeader = "urn:iso:std:iso:ts:21496:-1\x00"

// ISO 21496-1 version zero stores headrooms followed by five rationals
// per channel. Older encoders can share a denominator across all values.
func parseISO(b []byte) *metadata.GainMapMetadata {
	be := binary.BigEndian
	if len(b) < 5 || be.Uint16(b) != 0 {
		return nil
	}
	flags := b[4]
	m := &metadata.GainMapMetadata{Standard: "ISO 21496-1", Version: strconv.Itoa(int(be.Uint16(b[2:]))), UseBaseColorSpace: flags&0x40 != 0}
	b = b[5:]
	channels := 1
	if flags&0x80 != 0 {
		channels = 3
	}
	common := flags&8 != 0
	count := 2 + 5*channels
	if (!common && len(b) < 8*count) || (common && len(b) < 4*(1+count)) {
		return nil
	}
	var den uint32
	if common {
		den = be.Uint32(b)
		b = b[4:]
	}
	valid := true
	read := func(signed bool) float64 {
		n := be.Uint32(b)
		b = b[4:]
		if !common {
			den = be.Uint32(b)
			b = b[4:]
		}
		if den == 0 {
			valid = false
			return 0
		}
		if signed {
			return float64(int32(n)) / float64(den)
		}
		return float64(n) / float64(den)
	}
	base, alt := read(false), read(false)
	m.BaseRenditionIsHDR = base > alt || flags&4 != 0
	m.HDRCapacityMin, m.HDRCapacityMax = min(base, alt), max(base, alt)
	for i := range 3 {
		if i < channels {
			m.GainMapMin[i], m.GainMapMax[i], m.Gamma[i] = read(true), read(true), read(false)
			m.OffsetSDR[i], m.OffsetHDR[i] = read(true), read(true)
			if m.BaseRenditionIsHDR {
				m.OffsetSDR[i], m.OffsetHDR[i] = m.OffsetHDR[i], m.OffsetSDR[i]
			}
		} else {
			m.GainMapMin[i], m.GainMapMax[i], m.Gamma[i] = m.GainMapMin[0], m.GainMapMax[0], m.Gamma[0]
			m.OffsetSDR[i], m.OffsetHDR[i] = m.OffsetSDR[0], m.OffsetHDR[0]
		}
	}
	if !valid {
		return nil
	}
	return m
}
