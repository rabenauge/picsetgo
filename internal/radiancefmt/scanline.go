package radiancefmt

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	FlatScanline = 1 << iota
	OldRLE
	ComponentRLE
)

func CanUseRLE(width int) bool { return width >= 8 && width <= 32767 }

// ReadScanlines accepts a nil pixel slice to validate the raster without an
// image-sized allocation. File order is preserved for both kinds of RLE.
func ReadScanlines(ctx context.Context, data []byte, h Header, pixels [][4]byte) (remaining int, modes int, err error) {
	start, rowStep, pixelStep := h.rasterOrder()
	for row := range h.Major.Length {
		if err := ctx.Err(); err != nil {
			return 0, 0, err
		}
		var mode int
		data, mode, err = readScanline(data, h.Minor.Length, pixels, start, pixelStep)
		if err != nil {
			return 0, 0, fmt.Errorf("radiance: scanline %d: %w", row, err)
		}
		modes |= mode
		start += rowStep
	}
	return len(data), modes, nil
}

func readScanline(data []byte, width int, pixels [][4]byte, start, step int) ([]byte, int, error) {
	if len(data) < 4 {
		return nil, 0, io.ErrUnexpectedEOF
	}
	if CanUseRLE(width) && data[0] == 2 && data[1] == 2 && data[2]&0x80 == 0 {
		if int(binary.BigEndian.Uint16(data[2:4])) != width {
			return nil, 0, errors.New("component RLE width mismatch")
		}
		rest, err := readComponentRLE(data[4:], width, pixels, start, step)
		return rest, ComponentRLE, err
	}
	// A complete row with no old-RLE marker can be consumed in bulk.
	// An unaligned match is harmless: the regular decoder checks pixel boundaries.
	if len(data) >= 4*width && bytes.Index(data[:4*width], []byte{1, 1, 1}) < 0 {
		row := data[:4*width]
		if pixels != nil {
			for i := range width {
				pixels[start+i*step] = [4]byte(row[4*i:])
			}
		}
		return data[4*width:], FlatScanline, nil
	}
	mode := FlatScanline
	var previous [4]byte
	var shift uint
	for x := 0; x < width; {
		if len(data) < 4 {
			return nil, 0, io.ErrUnexpectedEOF
		}
		p := [4]byte(data[:4])
		data = data[4:]
		if p[0] == 1 && p[1] == 1 && p[2] == 1 {
			mode = OldRLE
			if x == 0 || shift >= 32 {
				return nil, 0, errors.New("invalid old RLE repeat")
			}
			n := uint64(p[3]) << shift
			if n > uint64(width-x) {
				return nil, 0, errors.New("old RLE repeat crosses scanline")
			}
			if pixels != nil {
				for i := range int(n) {
					pixels[start+(x+i)*step] = previous
				}
			}
			x += int(n)
			shift += 8
			continue
		}
		previous = p
		shift = 0
		if pixels != nil {
			pixels[start+x*step] = p
		}
		x++
	}
	return data, mode, nil
}

func readComponentRLE(data []byte, width int, pixels [][4]byte, start, step int) ([]byte, error) {
	for channel := range 4 {
		for x := 0; x < width; {
			if len(data) < 2 {
				return nil, io.ErrUnexpectedEOF
			}
			code := int(data[0])
			data = data[1:]
			count := code
			if code > 128 {
				count -= 128
			}
			if count == 0 || count > width-x {
				return nil, errors.New("invalid component RLE packet length")
			}
			if code > 128 {
				if pixels != nil {
					value := data[0]
					if step == 1 {
						run := pixels[start+x:][:count]
						for i := range run {
							run[i][channel] = value
						}
					} else {
						for i := range count {
							pixels[start+(x+i)*step][channel] = value
						}
					}
				}
				data = data[1:]
			} else {
				if len(data) < count {
					return nil, io.ErrUnexpectedEOF
				}
				if pixels != nil {
					if step == 1 {
						run := pixels[start+x:][:count]
						for i, sample := range data[:count] {
							run[i][channel] = sample
						}
					} else {
						for i, sample := range data[:count] {
							pixels[start+(x+i)*step][channel] = sample
						}
					}
				}
				data = data[count:]
			}
			x += count
		}
	}
	return data, nil
}
