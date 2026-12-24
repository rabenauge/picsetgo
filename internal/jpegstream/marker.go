// Package jpegstream walks JPEG markers without decoding pixels.
package jpegstream

import (
	"bytes"
	"context"
	"errors"
)

// NextMarker leaves entropy bytes, FF00 byte stuffing, restart markers and
// fill bytes in the original stream, including between progressive scans.
func NextMarker(ctx context.Context, data []byte, pos int, scan bool) (int, int, error) {
	for pos < len(data) {
		if err := ctx.Err(); err != nil {
			return 0, 0, err
		}
		if scan {
			block := data[pos : pos+min(len(data)-pos, 64<<10)]
			i := bytes.IndexByte(block, 0xff)
			if i < 0 {
				pos += len(block)
				continue
			}
			pos += i
		}
		if data[pos] != 0xff {
			return 0, 0, errors.New("JPEG: expected marker")
		}
		for pos < len(data) && data[pos] == 0xff {
			pos++
		}
		if pos == len(data) {
			break
		}
		id := data[pos]
		if scan && (id == 0 || id >= 0xd0 && id <= 0xd7) {
			pos++
			continue
		}
		return pos - 1, pos + 1, nil
	}
	return 0, 0, errors.New("JPEG: missing end marker")
}
