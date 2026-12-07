package atarist

import (
	"context"
	"errors"
)

// A nil output scans the exact same packet boundaries without allocating the
// decompressed screen. Stop at the screen end; remaining bytes are metadata.
func unpack(ctx context.Context, src, out []byte) (int, error) {
	offset, i := 0, 0
	for i < len(src) && offset < 32000 {
		if i&1023 == 0 {
			if e := ctx.Err(); e != nil {
				return 0, e
			}
		}
		control := int(int8(src[i]))
		i++
		if control == -128 {
			continue
		}
		count := 1 - control
		if control >= 0 {
			count = control + 1
		}
		if offset+count > 32000 {
			return 0, errors.New("atarist: PackBits run exceeds screen size")
		}
		if control >= 0 {
			if i+count > len(src) {
				return 0, errors.New("atarist: truncated PackBits literal")
			}
			if out != nil {
				copy(out[offset:offset+count], src[i:i+count])
			}
			i += count
		} else {
			if i >= len(src) {
				return 0, errors.New("atarist: missing PackBits repeat byte")
			}
			if out != nil {
				for j := offset; j < offset+count; j++ {
					out[j] = src[i]
				}
			}
			i++
		}
		offset += count
	}
	if e := ctx.Err(); e != nil {
		return 0, e
	}
	if offset != 32000 {
		return 0, errors.New("atarist: incomplete PackBits screen")
	}
	return i, nil
}
