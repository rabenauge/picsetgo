// Package exifcomment decodes and encodes the EXIF UserComment tag.
package exifcomment

import (
	"bytes"
	"encoding/binary"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/japanese"
)

// Tag is the UserComment entry in the ExifIFD.
const Tag = 0x9286

// MaxBytes bounds each encoded value, including its encoding identifier.
const MaxBytes = 65535

// Each encoding identifier occupies the first eight bytes of the value.
const (
	asciiPrefix   = "ASCII\x00\x00\x00"
	unicodePrefix = "UNICODE\x00"
	jis           = "JIS\x00\x00\x00\x00\x00"
)

// Decode reads an ExifIFD UserComment payload. Missing or unknown encoding
// identifiers cannot safely imply UTF-8.
func Decode(raw []byte, order binary.ByteOrder) (string, bool) {
	if len(raw) < 8 || len(raw) > MaxBytes {
		return "", false
	}
	b := raw[8:]
	switch string(raw[:8]) {
	case unicodePrefix:
		return decodeCommentUTF16(b, order)
	case asciiPrefix, jis:
		b = bytes.TrimRight(b, "\x00")
		if bytes.IndexByte(b, 0) >= 0 {
			return "", false
		}
		if string(raw[:8]) == asciiPrefix {
			if !ascii(b) {
				return "", false
			}
			return string(b), true
		}
		// Raw JIS X 0208 pairs have an implicit initial character set. Also
		// accept streams with explicit ISO-2022-JP escape sequences.
		if bytes.IndexByte(b, 0x1b) < 0 {
			if len(b)%2 != 0 {
				return "", false
			}
			for _, c := range b {
				if c < 0x21 || c > 0x7e {
					return "", false
				}
			}
			b = append([]byte("\x1b$B"), b...)
		}
		text, err := japanese.ISO2022JP.NewDecoder().Bytes(b)
		if err != nil || bytes.ContainsRune(text, utf8.RuneError) {
			return "", false
		}
		return string(text), true
	}
	return "", false
}

func decodeCommentUTF16(b []byte, order binary.ByteOrder) (string, bool) {
	if len(b)%2 != 0 {
		return "", false
	}
	if len(b) >= 2 {
		switch binary.BigEndian.Uint16(b) {
		case 0xfeff:
			order, b = binary.BigEndian, b[2:]
		case 0xfffe:
			order, b = binary.LittleEndian, b[2:]
		}
	}
	var out strings.Builder
	for len(b) > 0 {
		r := rune(order.Uint16(b))
		b = b[2:]
		if r == 0 {
			return out.String(), len(bytes.Trim(b, "\x00")) == 0
		}
		if utf16.IsSurrogate(r) {
			if len(b) < 2 {
				return "", false
			}
			r = utf16.DecodeRune(r, rune(order.Uint16(b)))
			if r == utf8.RuneError {
				return "", false
			}
			b = b[2:]
		}
		out.WriteRune(r)
	}
	return out.String(), true
}

func ascii(b []byte) bool {
	for _, c := range b {
		if c >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// Encode writes ASCII when possible, otherwise UTF-16 in TIFF byte order
// with an explicit byte order mark. The caller supplies validated UTF-8 text
// without embedded NUL. A nil result indicates an oversized value.
func Encode(value string, order binary.ByteOrder) []byte {
	if len(value) > MaxBytes-len(asciiPrefix) {
		return nil
	}
	if ascii([]byte(value)) {
		return append([]byte(asciiPrefix), value...)
	}
	units := utf16.Encode([]rune(value))
	if len(units) > (MaxBytes-10)/2 {
		return nil
	}
	b := make([]byte, 10+2*len(units))
	copy(b, unicodePrefix)
	order.PutUint16(b[8:], 0xfeff)
	for i, unit := range units {
		order.PutUint16(b[10+2*i:], unit)
	}
	return b
}
