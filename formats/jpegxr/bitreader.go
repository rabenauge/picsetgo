package jpegxr

import (
	"io"
)

// bitReader reads most-significant bits first and retains the first error.
// Header parsing uses src and packet parsing uses bounded slices of data.
type bitReader struct {
	data []byte
	src  io.Reader
	pos  int
	bits uint8
	buf  byte
	err  error
}

func (r *bitReader) read(n int) uint32 {
	var value uint32
	for n > 0 && r.err == nil {
		if r.bits == 0 {
			if r.src != nil {
				var b [1]byte
				if _, err := io.ReadFull(r.src, b[:]); err != nil {
					if err == io.EOF {
						err = io.ErrUnexpectedEOF
					}
					r.err = err
					return 0
				}
				r.buf = b[0]
			} else {
				if r.pos == len(r.data) {
					r.err = io.ErrUnexpectedEOF
					return 0
				}
				r.buf = r.data[r.pos]
			}
			r.pos++
			r.bits = 8
		}
		take := min(n, int(r.bits))
		r.bits -= uint8(take)
		value = value<<take | uint32(r.buf>>r.bits)&(1<<take-1)
		n -= take
	}
	return value
}

func (r *bitReader) bit() bool { return r.read(1) != 0 }

func (r *bitReader) signed(n int) int64 {
	value := int64(r.read(n))
	if value != 0 && r.bit() {
		return -value
	}
	return value
}

func (r *bitReader) align() { r.bits = 0 }

// variableWord implements the byte-aligned VLW_ESC code (T.832 §8.2.4).
func (r *bitReader) variableWord() (value uint64, escape byte) {
	first := r.read(8)
	switch {
	case first < 0xfb:
		return uint64(first<<8 | r.read(8)), 0
	case first == 0xfb:
		return uint64(r.read(32)), 0
	case first == 0xfc:
		high := uint64(r.read(32))
		return high<<32 | uint64(r.read(32)), 0
	default:
		return 0, byte(first)
	}
}
