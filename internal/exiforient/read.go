// Package exiforient reads the primary image orientation without decoding pixels.
package exiforient

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"iter"

	"github.com/rabenauge/picsetgo/internal/bigtiff"
)

// JPEG reads APP1 segments before the first scan. The pixel decoder
// validates the JPEG separately. Unusable metadata defaults to upright.
func JPEG(data []byte) int {
	for marker, segment := range JPEGSegments(data) {
		if marker == 0xe1 && bytes.HasPrefix(segment, []byte("Exif\x00\x00")) {
			return TIFF(segment[6:])
		}
	}
	return 1
}

func JPEGSegments(data []byte) iter.Seq2[byte, []byte] {
	return func(yield func(byte, []byte) bool) {
		if !bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
			return
		}
		for data = data[2:]; len(data) >= 2 && data[0] == 0xff; {
			marker := data[1]
			if marker == 0xff { // padding between markers
				data = data[1:]
				continue
			}
			data = data[2:]
			if marker == 0xda || marker == 0xd9 || len(data) < 2 {
				break
			}
			if marker == 0x01 || (marker >= 0xd0 && marker <= 0xd7) {
				continue
			}
			length := int(binary.BigEndian.Uint16(data))
			if length < 2 || length > len(data) {
				break
			}
			segment := data[2:length]
			if !yield(marker, segment) {
				return
			}
			data = data[length:]
		}
	}
}

// Only the first image directory describes the full-size picture. The linked
// thumbnail directory and private maker notes can carry different orientations.
func TIFF(data []byte) int {
	if len(data) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	offset := order.Uint32(data[4:8])
	if order.Uint16(data[2:4]) != 42 || offset < 8 || uint64(offset) > uint64(len(data)-2) {
		return 1
	}
	directory := data[offset:]
	count := int(order.Uint16(directory))
	entries := directory[2:]
	if count > len(entries)/12 {
		return 1
	}
	for i := 0; i < count; i++ {
		entry := entries[i*12:][:12]
		if order.Uint16(entry) == 0x0112 && order.Uint16(entry[2:]) == 3 && order.Uint32(entry[4:]) == 1 {
			value := int(order.Uint16(entry[8:]))
			if value >= 1 && value <= 8 {
				return value
			}
		}
	}
	return 1
}

// Read ignores unrelated containers and malformed tags. Chunk lengths are
// bounded before conversion to int, including on 32-bit WebAssembly.
func Read(format string, data []byte) int {
	switch format {
	case "tiff":
		if bigtiff.Match(data) {
			d, err := bigtiff.FirstDirectory(bytes.NewReader(data), int64(len(data)))
			if err != nil {
				return 1
			}
			return max(1, d.Orientation())
		}
		return TIFF(data)
	case "jpeg", "mpo":
		return JPEG(data)
	case "png":
		if !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
			return 1
		}
		for b := data[8:]; len(b) >= 12; {
			n := uint64(binary.BigEndian.Uint32(b))
			if n > uint64(len(b)-12) {
				break
			}
			if string(b[4:8]) == "eXIf" {
				if crc32.ChecksumIEEE(b[4:8+n]) != binary.BigEndian.Uint32(b[8+n:]) {
					return 1
				}
				return TIFF(b[8 : 8+n])
			}
			if string(b[4:8]) == "IEND" {
				break
			}
			b = b[12+n:]
		}
	case "webp":
		if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
			return 1
		}
		end := uint64(binary.LittleEndian.Uint32(data[4:])) + 8
		if end < 12 || end > uint64(len(data)) {
			return 1
		}
		for b := data[12:end]; len(b) >= 8; {
			n := uint64(binary.LittleEndian.Uint32(b[4:]))
			size := 8 + n + n%2
			if size > uint64(len(b)) {
				break
			}
			if string(b[:4]) == "EXIF" {
				return TIFF(bytes.TrimPrefix(b[8:8+n], []byte("Exif\x00\x00")))
			}
			b = b[size:]
		}
	}
	return 1
}
