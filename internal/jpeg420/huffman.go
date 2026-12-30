package jpeg420

import "encoding/binary"

const lookupBits = 9

type huffman struct {
	quick              [1 << lookupBits]uint32 // signed coefficient, code length and symbol
	first, end, offset [17]int
	values             []byte
}

// Construct canonical codes from the sixteen length counts in each DHT.
func (d *decoder) huffmanTables(p []byte) bool {
	if len(p) == 0 {
		return false
	}
	for len(p) > 0 {
		if len(p) < 17 || p[0]&^0x11 != 0 {
			return false
		}
		t := &d.tables[p[0]&1]
		h := &t.dc
		if p[0]&16 != 0 {
			h = &t.ac
		}
		if h.values != nil {
			return false
		}
		code, total := 0, 0
		for n := 1; n <= 16; n++ {
			code *= 2
			count := int(p[n])
			h.first[n], h.end[n], h.offset[n] = code, code+count, total
			code += count
			total += count
			if code >= 1<<n { // An all-ones code is reserved.
				return false
			}
		}
		if total == 0 || total > 256 || total > len(p)-17 {
			return false
		}
		h.values = p[17 : 17+total]
		p = p[17+total:]
		for n := 1; n <= lookupBits; n++ {
			for v := h.first[n]; v < h.end[n]; v++ {
				symbol := h.values[h.offset[n]+v-h.first[n]]
				entry := uint32(n)<<8 | uint32(symbol)
				size := int(symbol & 15)
				for j := v << (lookupBits - n); j < (v+1)<<(lookupBits-n); j++ {
					h.quick[j] = entry
					// For a short run/size code, the same prefix can also
					// contain all of the magnitude bits.
					if h == &t.ac && size > 0 && n+size <= lookupBits {
						value := (j >> (lookupBits - n - size)) & ((1 << size) - 1)
						if value < 1<<(size-1) {
							value -= 1<<size - 1
						}
						h.quick[j] |= uint32(value) << 16
					}
				}
			}
		}
	}
	return true
}

// Valid bits are left-aligned. Stop filling at an unescaped marker.
// A negative bit count invalidates the block, including short final codes.
type bits struct {
	data []byte
	word uint64
	pos  int
	n    int
}

func (b *bits) fill() {
	// Read four entropy bytes in one load when there is no 0xff byte.
	// A marker or stuffed byte needs the byte-at-a-time path.
	if len(b.data)-b.pos >= 4 {
		v := binary.BigEndian.Uint32(b.data[b.pos:])
		x := ^v
		if (x-0x01010101)&^x&0x80808080 == 0 {
			b.word |= uint64(v) << (32 - b.n)
			b.n += 32
			b.pos += 4
			return
		}
	}
	for b.n <= 56 && b.pos < len(b.data)-1 {
		v := b.data[b.pos]
		if v == 255 {
			if b.data[b.pos+1] != 0 {
				return
			}
			b.pos++
		}
		b.pos++
		b.word |= uint64(v) << (56 - b.n)
		b.n += 8
	}
}

func (b *bits) symbol(h *huffman) byte {
	if b.n < 16 {
		if b.n < 0 {
			return 255
		}
		b.fill()
	}
	entry := h.quick[b.word>>(64-lookupBits)]
	if entry != 0 {
		n := int(byte(entry >> 8))
		b.word <<= n
		b.n -= n
		return byte(entry)
	}
	for n := lookupBits + 1; n <= 16 && n <= b.n; n++ {
		v := int(b.word >> (64 - n))
		if v >= h.first[n] && v < h.end[n] {
			b.word <<= n
			b.n -= n
			return h.values[h.offset[n]+v-h.first[n]]
		}
	}
	return 255
}

// acValue combines the run and its signed value for non-refinement AC scans.
// A valid magnitude is never zero, so a zero upper half selects the
// ordinary reader for longer values and for run-only symbols.
func (b *bits) acValue(h *huffman) (byte, int32) {
	if b.n < 16 {
		if b.n < 0 {
			return 255, 0
		}
		b.fill()
	}
	entry := h.quick[b.word>>(64-lookupBits)]
	if entry == 0 {
		rs := b.symbol(h)
		return rs, b.extend(rs & 15)
	}
	rs := byte(entry)
	n := int(byte(entry >> 8))
	value := int32(entry) >> 16
	if value != 0 {
		n += int(rs & 15)
	}
	b.word <<= n
	b.n -= n
	if value == 0 && rs&15 != 0 {
		value = b.extend(rs & 15)
	}
	return rs, value
}

func (b *bits) extend(n byte) int32 {
	if n == 0 {
		return 0
	}
	if b.n < int(n) {
		if b.n < 0 {
			return 0
		}
		b.fill()
	}
	v := int32(b.word >> (64 - n))
	b.word <<= n
	b.n -= int(n)
	if v < 1<<(n-1) {
		v -= 1<<n - 1
	}
	return v
}
