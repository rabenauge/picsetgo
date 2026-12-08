package pngimage

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"testing"
)

func TestOversizedIHDRUsesCheckedConfig(t *testing.T) {
	header := make([]byte, 33)
	copy(header, "\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR")
	header[24], header[25] = 16, 6 // RGBA16
	for _, side := range []uint32{9000, 10001, 0x80000000} {
		binary.BigEndian.PutUint32(header[16:], side)
		binary.BigEndian.PutUint32(header[20:], side)
		binary.BigEndian.PutUint32(header[29:], crc32.ChecksumIEEE(header[12:29]))
		if FitsHeader(header) {
			t.Fatalf("accepted %d×%d as a small raster", side, side)
		}
		_, configErr := DecodeConfig(bytes.NewReader(header))
		if _, err := Decode(header); err == nil || configErr == nil || err.Error() != configErr.Error() {
			t.Fatalf("%d×%d: Decode = %v, DecodeConfig = %v", side, side, err, configErr)
		}
	}
}
