package jpeg420

const lookupBits = 9

type huffman struct {
	quick              [1 << lookupBits]uint16 // bit count and symbol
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
				entry := uint16(n)<<8 | uint16(h.values[h.offset[n]+v-h.first[n]])
				for j := v << (lookupBits - n); j < (v+1)<<(lookupBits-n); j++ {
					h.quick[j] = entry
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
	word uint32
	n    int
}

func (b *bits) fill() {
	for b.n <= 24 && len(b.data) >= 2 {
		v := b.data[0]
		if v == 255 {
			if b.data[1] != 0 {
				return
			}
			b.data = b.data[1:]
		}
		b.data = b.data[1:]
		b.word |= uint32(v) << (24 - b.n)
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
	entry := h.quick[b.word>>(32-lookupBits)]
	if entry != 0 {
		n := int(entry >> 8)
		b.word <<= n
		b.n -= n
		return byte(entry)
	}
	for n := lookupBits + 1; n <= 16 && n <= b.n; n++ {
		v := int(b.word >> (32 - n))
		if v >= h.first[n] && v < h.end[n] {
			b.word <<= n
			b.n -= n
			return h.values[h.offset[n]+v-h.first[n]]
		}
	}
	return 255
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
	v := int32(b.word >> (32 - n))
	b.word <<= n
	b.n -= int(n)
	if v < 1<<(n-1) {
		v -= 1<<n - 1
	}
	return v
}
