package testfixture

import "encoding/binary"

// GXT has three Vita textures, two P4 palettes and one P8 palette.
func GXT() []byte {
	const pixels = 128
	const palettes = pixels + 64
	b := make([]byte, palettes+2*64+1024)
	o := binary.LittleEndian
	copy(b, "GXT\x00")
	o.PutUint32(b[4:], 0x10000003)
	o.PutUint32(b[8:], 3)
	o.PutUint32(b[12:], pixels)
	o.PutUint32(b[16:], uint32(len(b)-pixels))
	o.PutUint32(b[20:], 2)
	o.PutUint32(b[24:], 1)
	entry := func(i, start, size, palette, layout, format uint32, w, h uint16, mips byte) {
		e := b[32+32*i:]
		for j, v := range []uint32{start, size, palette, 0, layout, format} {
			o.PutUint32(e[j*4:], v)
		}
		o.PutUint16(e[24:], w)
		o.PutUint16(e[26:], h)
		e[28] = mips
	}
	entry(0, pixels, 8, 1, 0, 0x94000000, 4, 4, 1)
	entry(1, pixels+8, 24, 0, 0x60000000, 0x95001000, 3, 2, 2)
	entry(2, pixels+32, 32, 0xffffffff, 0, 0x85000000, 8, 4, 3)
	b[pixels], b[pixels+1] = 0x21, 0x03
	copy(b[palettes+64+4:], []byte{1, 2, 3, 0, 4, 5, 6, 127, 7, 8, 9, 255})
	b[pixels+8+8+2] = 255
	b[pixels+8+16] = 42
	copy(b[palettes+128+255*4:], []byte{90, 80, 70, 255})
	copy(b[palettes+128+42*4:], []byte{33, 22, 11, 44})
	for i, c := range []uint16{0xf800, 0x07e0, 0x001f, 0xffff} {
		o.PutUint16(b[pixels+32+i*8:], c)
	}
	return b
}
