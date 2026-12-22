package bitplane

import (
	"errors"
	"fmt"
)

// WalkDEGAS checks a PackBits screen and optionally expands it into dst.
// A nil destination validates the stream without allocating pixels.
func WalkDEGAS(src, dst []byte, size int) error {
	written := 0
	for i := 0; i < len(src) && written < size; {
		n := int(int8(src[i]))
		i++
		switch {
		case n >= 0:
			count := n + 1
			if count > len(src)-i {
				return errors.New("DEGAS PackBits literal overruns input")
			}
			// Legacy DEGAS accepts a final packet extending past the screen.
			if dst != nil {
				copy(dst[written:], src[i:i+count])
			}
			written += min(count, size-written)
			i += count
		case n != -128:
			if i >= len(src) {
				return errors.New("DEGAS PackBits repeat missing byte")
			}
			end := written + min(1-n, size-written)
			if dst != nil {
				for j := written; j < end; j++ {
					dst[j] = src[i]
				}
			}
			written = end
			i++
		}
	}
	if written < size {
		return fmt.Errorf("DEGAS PackBits output too short: got %d bytes, need %d", written, size)
	}
	return nil
}
