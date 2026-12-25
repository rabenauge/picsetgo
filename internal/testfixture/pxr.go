package testfixture

import "encoding/binary"

// PXR builds a small Photoshop-style single-tile raster.
func PXR() []byte {
	b := make([]byte, 1024)
	copy(b, "\x80\xe8\x00\x00\x01\x00Studio test")
	for i, v := range []uint16{2, 2, 2, 2, 14, 2, 1024, 0} {
		binary.LittleEndian.PutUint16(b[416+2*i:], v)
	}
	binary.LittleEndian.PutUint32(b[512:], 1024)
	binary.LittleEndian.PutUint32(b[516:], 12)
	return append(b, 255, 0, 0, 0, 255, 0, 0, 0, 255, 13, 24, 35)
}
