package atari8

import (
	"context"
	"errors"
)

// walkPic validates the complete expansion before any bitmap allocation. A nil
// destination performs preflight; repeat/literal overshoot never allocates a run.
func walkPic(ctx context.Context, data []byte, offset int, out []byte) error {
	produced := 0
	for offset < len(data) && produced < 7680 {
		if e := ctx.Err(); e != nil {
			return e
		}
		command := int(data[offset])
		offset++
		repeated := command < 128
		count := command & 127
		if count == 0 {
			if offset+2 > len(data) {
				return errors.New("atari8: truncated PIC extended run")
			}
			count = int(data[offset])<<8 | int(data[offset+1])
			offset += 2
		}
		if count == 0 || count > 7680-produced {
			return errors.New("atari8: invalid PIC run length or expansion overshoot")
		}
		if repeated {
			if offset >= len(data) {
				return errors.New("atari8: truncated PIC repeated run")
			}
			if out != nil {
				for i := 0; i < count; i++ {
					out[produced+i] = data[offset]
				}
			}
			offset++
		} else {
			if count > len(data)-offset {
				return errors.New("atari8: truncated PIC literal run")
			}
			if out != nil {
				copy(out[produced:produced+count], data[offset:offset+count])
			}
			offset += count
		}
		produced += count
	}
	if produced != 7680 {
		return errors.New("atari8: PIC RLE does not expand to 7680 bytes")
	}
	return ctx.Err()
}
func picPreflight(ctx context.Context, data []byte) (int, int, error) {
	if len(data) < 22 || data[0] != 255 || data[1] != 128 || data[2] != 201 || data[3] != 199 {
		return 0, 0, errors.New("atari8: invalid Micro Illustrator PIC signature")
	}
	offset := int(data[4]) | int(data[5])<<8
	kind := int(data[7])
	if offset < 21 || data[6] != 1 || data[9] != 0 || data[10] != 40 || data[11] != 0 || data[12] != 192 {
		return 0, 0, errors.New("atari8: unsupported PIC header")
	}
	offset++
	if kind == 0 {
		if offset > len(data) || 7680 > len(data)-offset {
			return 0, 0, errors.New("atari8: PIC bitmap is truncated")
		}
	} else {
		if e := walkPic(ctx, data, offset, nil); e != nil {
			return 0, 0, e
		}
		if kind != 1 && kind != 2 {
			return 0, 0, errors.New("atari8: unsupported PIC compression type")
		}
	}
	return offset, kind, ctx.Err()
}
func expandPic(ctx context.Context, data []byte, offset, kind int) ([]byte, error) {
	linear := make([]byte, 7680)
	if e := walkPic(ctx, data, offset, linear); e != nil {
		return nil, e
	}
	if kind == 2 {
		return linear, nil
	}
	bitmap := make([]byte, 7680)
	input := 0
	for x := 0; x < 40; x++ {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		for start := x; start < 80; start += 40 {
			for out := start; out < 7680; out += 80 {
				bitmap[out] = linear[input]
				input++
			}
		}
	}
	return bitmap, nil
}
