package basiscodec

// Basis uses the non-reflected 0x1021 polynomial, initialized and finalized
// with all bits set (CRC-16/GENIBUS).
var crcTable = func() (out [256]uint16) {
	for i := range out {
		n := uint16(i) << 8
		for range 8 {
			if n&0x8000 != 0 {
				n = n<<1 ^ 0x1021
			} else {
				n <<= 1
			}
		}
		out[i] = n
	}
	return
}()

// Checksum computes the CRC used in Basis file headers.
func Checksum(b []byte) uint16 {
	crc := uint16(0xffff)
	for _, v := range b {
		crc = crc<<8 ^ crcTable[byte(crc>>8)^v]
	}
	return ^crc
}
