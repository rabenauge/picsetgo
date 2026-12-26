package testfixture

import "encoding/binary"

// BCLIM stores a 9x3 RGBA8 image across two Morton tiles.
func BCLIM() []byte {
	const size = 16 * 8 * 4
	b := make([]byte, size+40)
	copy(b, []byte{128, 0x33, 0x22, 0x11})
	copy(b[6*4:], []byte{255, 0, 255, 0})   // x=2, y=1
	copy(b[256+8*4:], []byte{0, 255, 0, 0}) // x=8, y=2
	f := b[size:]
	copy(f, "CLIM\xff\xfe\x14\x00\x00\x00\x02\x02")
	o := binary.LittleEndian
	o.PutUint32(f[12:], uint32(len(b)))
	o.PutUint32(f[16:], 1)
	copy(f[20:], "imag")
	o.PutUint32(f[24:], 16)
	o.PutUint16(f[28:], 9)
	o.PutUint16(f[30:], 3)
	f[32] = 9
	o.PutUint16(f[34:], 128)
	o.PutUint32(f[36:], size)
	return b
}

// CTPK stores a single RGB565 level and a two-level ETC1A4 texture.
func CTPK() []byte {
	b := make([]byte, 256+128+192)
	o := binary.LittleEndian
	copy(b, "CTPK")
	o.PutUint16(b[4:], 1)
	o.PutUint16(b[6:], 2)
	o.PutUint32(b[8:], 256)
	o.PutUint32(b[12:], 320)
	for i := range 2 {
		e := b[32+32*i:]
		o.PutUint32(e, uint32(108+8*i))
		o.PutUint32(e[4:], uint32(128+64*i))
		o.PutUint32(e[8:], uint32(128*i))
		o.PutUint32(e[12:], uint32(3+10*i))
		o.PutUint16(e[16:], uint16(8+8*i))
		o.PutUint16(e[18:], 8)
		e[20], e[21] = byte(i+1), 2
		o.PutUint32(e[24:], uint32(64-28*i))
		o.PutUint32(e[28:], uint32(1234+i))
	}
	o.PutUint32(b[96:], 128)
	o.PutUint32(b[100:], 128)
	o.PutUint32(b[104:], 64)
	copy(b[108:], "red.tga\x00mask.tga\x00")
	o.PutUint16(b[256:], 0xf800)
	// ETC1 reference block 36b58fe0edab0123, stored little-endian.
	// Alpha nibble x*4+y identifies each coordinate.
	o.PutUint64(b[512:], 0xfedcba9876543210)
	o.PutUint64(b[520:], 0x36b58fe0edab0123)
	return b
}
