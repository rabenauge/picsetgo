package workbench

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image/png"
)

const pngSignature = "\x89PNG\r\n\x1a\n"

func isPNG(data []byte) bool {
	return len(data) >= len(pngSignature) && string(data[:len(pngSignature)]) == pngSignature
}

// MatchPNG identifies a checksummed icOn chunk or consecutive PNG states.
func MatchPNG(data []byte) bool {
	end, hasMetadata := ScanPNG(data, false, nil)
	if end == 0 {
		return false
	}
	if hasMetadata {
		return true
	}
	selected := data[end:]
	selectedEnd, _ := ScanPNG(selected, true, nil)
	if selectedEnd == 0 {
		return false
	}
	_, err := png.DecodeConfig(bytes.NewReader(selected[:selectedEnd]))
	return err == nil
}

// ScanPNG follows chunk boundaries through IEND, so an embedded
// PNG signature or chunk name inside image data cannot match. The first
// stream can still yield a reliable boundary if its pixel data is damaged.
func ScanPNG(data []byte, verifyChecksums bool, visit func([]byte)) (end int, hasMetadata bool) {
	if !isPNG(data) {
		return 0, false
	}
	const chunkOverhead = 12 // length, type and CRC
	seenIDAT := false
	for offset := len(pngSignature); len(data)-offset >= chunkOverhead; {
		length := binary.BigEndian.Uint32(data[offset:])
		if length > 0x7fffffff || uint64(length) > uint64(len(data)-offset-chunkOverhead) {
			break
		}
		next := offset + chunkOverhead + int(length)
		kind := string(data[offset+4 : offset+8])
		if offset == len(pngSignature) {
			if kind != "IHDR" || length != 13 {
				return 0, false
			}
		} else if kind == "IHDR" {
			return 0, false
		}
		if kind == "icOn" || verifyChecksums {
			validCRC := crc32.ChecksumIEEE(data[offset+4:next-4]) == binary.BigEndian.Uint32(data[next-4:next])
			if verifyChecksums && !validCRC {
				return 0, false
			}
			if kind == "icOn" && validCRC {
				hasMetadata = true
				if visit != nil {
					visit(data[offset+8 : next-4])
				}
			}
		}
		switch kind {
		case "IDAT":
			seenIDAT = true
		case "IEND":
			if seenIDAT && length == 0 {
				return next, hasMetadata
			}
			return 0, false
		}
		offset = next
	}
	return 0, false
}
