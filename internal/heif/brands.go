// Package heif shares container detection and optional libheif decoding for
// the HEIC and AVIF format packages.
package heif

import "encoding/binary"

// Detect identifies HEIC or AVIF brands in the leading ISO BMFF ftyp box.
// Generic HEIF brands alone do not specify the compression format.
func Detect(data []byte) string {
	if len(data) < 12 || string(data[4:8]) != "ftyp" {
		return ""
	}
	size := uint64(binary.BigEndian.Uint32(data[:4]))
	majorOffset := 8
	if size == 1 {
		if len(data) < 20 {
			return ""
		}
		size = binary.BigEndian.Uint64(data[8:16])
		majorOffset = 16
	}
	format := brandFormat(data[majorOffset : majorOffset+4])
	if size == 0 || size > uint64(len(data)) {
		size = uint64(len(data))
	}
	// A recognized major brand identifies even a truncated/invalid ftyp box.
	// Only complete compatible brands within the declared box are examined.
	for offset := majorOffset + 8; uint64(offset)+4 <= size; offset += 4 {
		candidate := brandFormat(data[offset : offset+4])
		if candidate == "avif" || format == "" {
			format = candidate
		}
	}
	return format
}

func brandFormat(brand []byte) string {
	switch string(brand) {
	case "avif", "avis":
		return "avif"
	case "heic", "heix", "hevc", "hevx":
		return "heic"
	default:
		return ""
	}
}
