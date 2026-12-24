package testfixture

import "encoding/binary"

// BNTX has two named Switch textures. The first is a block-linear BC1
// image. The second has two pitch-linear ASTC layers with two levels each.
func BNTX() []byte {
	b := make([]byte, 0x1200)
	le := binary.LittleEndian
	copy(b, "BNTX")
	le.PutUint32(b[8:], 0x40000)
	le.PutUint16(b[12:], 0xfeff)
	b[14], b[15] = 9, 8
	le.PutUint32(b[28:], uint32(len(b)))
	copy(b[32:], "NX  ")
	le.PutUint32(b[36:], 2)
	le.PutUint64(b[40:], 0x60)
	le.PutUint64(b[48:], 0x3f0)
	copy(b[0x3f0:], "BRTD")
	for i, name := range []string{"tiles", "clouds"} {
		pos := 0x100 + i*0x100
		le.PutUint64(b[0x60+8*i:], uint64(pos))
		t := b[pos:]
		copy(t, "BRTI")
		t[16], t[17] = 1, 2
		le.PutUint16(t[18:], uint16(i))
		le.PutUint16(t[22:], uint16(1+i))
		le.PutUint16(t[24:], 1)
		le.PutUint32(t[28:], []uint32{0x1a01, 0x3106}[i])
		le.PutUint32(t[36:], []uint32{35, 6}[i])
		le.PutUint32(t[40:], []uint32{33, 5}[i])
		le.PutUint32(t[44:], 1)
		le.PutUint32(t[48:], uint32(1+i))
		le.PutUint32(t[52:], uint32(1-i))
		le.PutUint32(t[80:], []uint32{2048, 1024}[i])
		le.PutUint32(t[84:], 512)
		le.PutUint32(t[88:], 0x05040302)
		le.PutUint32(t[92:], uint32(1+4*i))
		le.PutUint64(t[96:], uint64(pos+128))
		le.PutUint64(t[112:], uint64(pos+144))
		le.PutUint16(t[128:], uint16(len(name)))
		copy(t[130:], name)
		le.PutUint64(t[144:], uint64(0x400+i*2048))
	}
	le.PutUint64(b[0x298:], 0xd00)
	// Block (8,8) is the first block in the fourth GOB.
	le.PutUint16(b[0xa00:], 0xf800)
	for i, c := range []byte{20, 40, 60, 80} {
		copy(b[0xc00+256*i:], []byte{0xfc, 0xfd, 255, 255, 255, 255, 255, 255, c, c, 0, 0, 0, 0, 255, 255})
	}
	return b
}
