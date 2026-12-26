package testfixture

import "encoding/binary"

// GTX contains a micro-tiled image with swapped red and blue, followed by
// linear BC1 with its second level in a separate block.
func GTX() []byte {
	put := binary.BigEndian.PutUint32
	b := make([]byte, 32)
	copy(b, "Gfx2")
	put(b[4:], 32)
	put(b[8:], 7)
	put(b[16:], 2)
	block := func(kind, n int) []byte {
		p := len(b)
		b = append(b, make([]byte, 32+n)...)
		h := b[p:]
		copy(h, "BLK{")
		put(h[4:], 32)
		put(h[8:], 1)
		put(h[16:], uint32(kind))
		put(h[20:], uint32(n))
		return h[32:]
	}
	for i := range 2 {
		h := block(11, 156)
		for j, v := range []uint32{1, 8, 8, 1, 1, 26, 0, 1, 256, 0, 0, 0, 2, 0, 256, 8} {
			put(h[4*j:], v)
		}
		copy(h[132:], []byte{2, 1, 0, 3})
		if i == 0 {
			block(2, 4)
			d := block(12, 256)
			copy(d, []byte{51, 34, 17, 128})
			copy(d[16:], []byte{1, 2, 3, 4})
		} else {
			put(h[16:], 2)
			put(h[20:], 0x431)
			put(h[32:], 32)
			put(h[40:], 8)
			put(h[48:], 16)
			put(h[60:], 2)
			put(h[64:], 32)
			copy(h[132:], []byte{0, 1, 2, 3})
			block(12, 32)
			copy(block(13, 8), []byte{0, 248})
		}
	}
	block(1, 0)
	return b
}

// BFLIM uses Wii U 2D thin tiles with pipe/bank swizzle 3.
func BFLIM() []byte {
	b := make([]byte, 2048+40)
	copy(b[768:], []byte{17, 34, 51, 128})
	copy(b, []byte{16, 0, 0, 0})
	h := b[2048:]
	copy(h, "FLIM\xfe\xff\x00\x14\x03\x03\x00\x00")
	binary.BigEndian.PutUint32(h[12:], uint32(len(b)))
	copy(h[16:], "\x00\x01\x00\x00imag\x00\x00\x00\x10\x00\x20\x00\x10\x08\x00\x09\x64\x00\x00\x08\x00")
	return b
}

// XTX crosses both axes of a 64-byte x 8-row GOB and has a smaller mip.
func XTX() []byte {
	o := binary.LittleEndian
	b := make([]byte, 512+2560)
	copy(b, "DFvN")
	o.PutUint32(b[4:], 16)
	o.PutUint32(b[8:], 1)
	o.PutUint32(b[12:], 1)
	for _, p := range []int{16, 172} {
		h := b[p:]
		copy(h, "HBvN")
		o.PutUint32(h[4:], 36)
		o.PutUint64(h[8:], 120)
		o.PutUint64(h[16:], 36)
		o.PutUint32(h[24:], 2)
		if p == 172 {
			o.PutUint64(h[8:], 2560)
			o.PutUint64(h[16:], 340)
			o.PutUint32(h[24:], 3)
		}
	}
	h := b[52:]
	for i, v := range []uint32{2560, 0, 512, 17, 9, 1, 1, 0x25, 2, 2560, 0, 2048} {
		o.PutUint32(h[i*4:], v)
	}
	h[108] = 1
	copy(b[512:], []byte{17, 34, 51, 128})
	copy(b[512+1536:], []byte{55, 66, 77, 88})
	copy(b[512+2048:], []byte{255, 0, 0, 255})
	return b
}

// TXTR is an indexed Retro Studios texture with two complete GX tiles.
func TXTR() []byte {
	b := make([]byte, 20+32+64)
	copy(b, []byte{0, 0, 0, 4, 0, 8, 0, 8, 0, 0, 0, 2, 0, 0, 0, 1, 0, 1, 0, 16})
	copy(b[22:], []byte{7, 224, 248, 0})
	b[52], b[84] = 0x10, 0x20
	return b
}
