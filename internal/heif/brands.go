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

// MetadataFormat classifies a complete ftyp box and its validated payload,
// including generic HEIF and sequence brands used by the metadata adapter.
func MetadataFormat(raw, ftyp []byte) (string, bool) {
	brand := Detect(raw)
	generic, sequence := false, false
	for i := 0; i < len(ftyp); i += 4 {
		if i == 4 {
			continue // Minor version.
		}
		switch string(ftyp[i : i+4]) {
		case "mif1":
			generic = true
		case "msf1":
			generic, sequence = true, true
		case "heim", "heis":
			if brand == "" {
				brand = "heic"
			}
		case "avis", "hevc", "hevx", "hevm", "hevs":
			sequence = true
			if brand == "" {
				brand = "heic"
			}
		}
	}
	if brand == "" && generic {
		brand = "heif"
	}
	return brand, sequence
}
