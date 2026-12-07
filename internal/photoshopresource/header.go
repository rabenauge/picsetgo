// Package photoshopresource reads the Adobe image resource header shared by
// Photoshop documents and JPEG APP13 metadata.
package photoshopresource

import (
	"encoding/binary"
	"fmt"
	"io"
)

// Header consumes the signature, ID, padded Pascal name and payload size.
func Header(r io.Reader) (signature string, id uint16, size int64, err error) {
	var prefix [7]byte
	if _, err = io.ReadFull(r, prefix[:]); err != nil {
		return
	}
	signature = string(prefix[:4])
	switch signature {
	case "8BIM", "MeSa", "AgHg", "PHUT", "DCSR":
	default:
		return "", 0, 0, fmt.Errorf("invalid image resource signature %q", signature)
	}
	id = binary.BigEndian.Uint16(prefix[4:6])
	name := int(prefix[6])
	padded := name + (name+1)%2
	var tail [260]byte
	if _, err = io.ReadFull(r, tail[:padded+4]); err != nil {
		return
	}
	size = int64(binary.BigEndian.Uint32(tail[padded:]))
	return
}
