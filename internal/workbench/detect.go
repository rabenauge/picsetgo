package workbench

import (
	"encoding/binary"
	"hash/crc32"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// MatchPNGAt checks for a valid icOn chunk or consecutive PNG states.
// Only chunk headers, IHDR and icOn bytes are read. IDAT checksums and
// pixel validity are left to the image reader.
func MatchPNGAt(r io.ReaderAt, size int64) bool {
	if r == nil || size < 8 || size > imagelimit.MaxBytes {
		return false
	}
	var buf [33]byte
	off := int64(0)
	remaining := int64(16 << 20)
	for state := range 2 {
		if size-off < 33 {
			return false
		}
		if _, err := r.ReadAt(buf[:], off); err != nil || string(buf[:8]) != pngSignature || string(buf[8:16]) != "\x00\x00\x00\rIHDR" {
			return false
		}
		if state == 1 && (!validIHDR(buf[16:29]) || crc32.ChecksumIEEE(buf[12:29]) != binary.BigEndian.Uint32(buf[29:])) {
			return false
		}
		off += 33
		seenIDAT := false
		hasMetadata := false
		for count := 0; ; count++ {
			if count >= 65536 || size-off < 12 {
				return false
			}
			if _, err := r.ReadAt(buf[:8], off); err != nil {
				return false
			}
			n := int64(binary.BigEndian.Uint32(buf[:4]))
			if n > size-off-12 {
				return false
			}
			kind := string(buf[4:8])
			if kind == "IEND" {
				if n != 0 || !seenIDAT {
					return false
				}
				if hasMetadata || state == 1 {
					return true
				}
				off += 12
				break
			}
			switch kind {
			case "IHDR":
				return false
			case "IDAT":
				seenIDAT = true
			case "icOn":
				if n > remaining {
					return false
				}
				remaining -= n
				hash := crc32.NewIEEE()
				hash.Write(buf[4:8])
				if _, err := io.CopyN(hash, io.NewSectionReader(r, off+8, n), n); err != nil {
					return false
				}
				if _, err := r.ReadAt(buf[:4], off+8+n); err != nil {
					return false
				}
				hasMetadata = hasMetadata || hash.Sum32() == binary.BigEndian.Uint32(buf[:4])
			}
			off += 12 + n
		}
	}
	return false
}

func validIHDR(b []byte) bool {
	if int32(binary.BigEndian.Uint32(b)) <= 0 || int32(binary.BigEndian.Uint32(b[4:])) <= 0 || b[10] != 0 || b[11] != 0 || b[12] > 1 {
		return false
	}
	switch b[9] {
	case 0, 3:
		return b[8] == 1 || b[8] == 2 || b[8] == 4 || b[8] == 8 || b[9] == 0 && b[8] == 16
	case 2, 4, 6:
		return b[8] == 8 || b[8] == 16
	}
	return false
}
