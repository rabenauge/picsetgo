// Package bmff validates ISO base media file box headers independently of their contents.
package bmff

import (
	"encoding/binary"
	"errors"
	"io"
)

var ErrBoxSize = errors.New("invalid box size")

// Header accepts the bytes of a normal or extended header and the length
// remaining in its parent. A zero length extends to the end of that parent.
func Header(data []byte, remaining uint64) (header, size uint64, err error) {
	if len(data) < 8 || remaining < 8 {
		return 0, 0, io.ErrUnexpectedEOF
	}
	size = uint64(binary.BigEndian.Uint32(data))
	header = 8
	switch size {
	case 0:
		size = remaining
	case 1:
		if len(data) < 16 || remaining < 16 {
			return 0, 0, io.ErrUnexpectedEOF
		}
		header = 16
		size = binary.BigEndian.Uint64(data[8:])
	}
	if size < header || size > remaining {
		return 0, 0, ErrBoxSize
	}
	return header, size, nil
}
