package fits

import (
	"encoding/binary"
	"errors"
	"io"
)

// Rice blocks contain a split parameter followed by folded differences
// from the preceding sample. Parameters zero and max+1 select constant
// and verbatim blocks. The first difference is relative to the stored seed.
func rice(src []byte, n, width, block int) ([]byte, error) {
	if len(src) < width || block <= 0 {
		return nil, io.ErrUnexpectedEOF
	}
	var seed uint32
	var fsBits, maxFS int
	switch width {
	case 1:
		seed = uint32(src[0])
		fsBits, maxFS = 3, 6
	case 2:
		seed = uint32(binary.BigEndian.Uint16(src))
		fsBits, maxFS = 4, 14
	case 4:
		seed = binary.BigEndian.Uint32(src)
		fsBits, maxFS = 5, 25
	default:
		return nil, errors.New("FITS: unsupported Rice sample width")
	}
	r := bitReader{data: src[width:]}
	dst := make([]byte, 0, n*width)
	for n > 0 {
		split := int(r.read(fsBits)) - 1
		if split > maxFS {
			return nil, errors.New("FITS: invalid Rice split parameter")
		}
		for range min(n, block) {
			var code uint32
			if split == maxFS {
				code = r.read(width * 8)
			} else if split >= 0 {
				var q uint32
				for r.read(1) == 0 && !r.failed {
					q++
					if q > 0xffffffff>>split {
						return nil, errors.New("FITS: Rice quotient overflow")
					}
				}
				code = q<<split | r.read(split)
			}
			if r.failed {
				return nil, io.ErrUnexpectedEOF
			}
			seed += (code >> 1) ^ -(code & 1)
			switch width {
			case 1:
				dst = append(dst, byte(seed))
			case 2:
				dst = binary.BigEndian.AppendUint16(dst, uint16(seed))
			case 4:
				dst = binary.BigEndian.AppendUint32(dst, seed)
			}
		}
		n -= block
	}
	return dst, nil
}

type bitReader struct {
	data   []byte
	bits   uint64
	left   int
	failed bool
}

func (r *bitReader) read(n int) uint32 {
	for r.left < n {
		if len(r.data) == 0 {
			r.failed = true
			return 0
		}
		r.bits = r.bits<<8 | uint64(r.data[0])
		r.left += 8
		r.data = r.data[1:]
	}
	r.left -= n
	return uint32(r.bits >> r.left & ((1 << n) - 1))
}
