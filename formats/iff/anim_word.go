package iff

import (
	"encoding/binary"
	"fmt"
	"io"
)

// ANIM-7 keeps byte-sized instructions and word-sized pixels in separate
// streams per plane. ANIM-8 interleaves instructions and pixels in one stream.
func applyANIMWordDelta(dst, delta []byte, header *animHeader, rowBytes, rowStride, planes, height int) error {
	const tableSize = 16 * 4
	if header.bits&^1 != 0 {
		return fmt.Errorf("unsupported ANIM-%d option bits %#x", header.operation, header.bits)
	}
	if len(delta) < tableSize {
		return fmt.Errorf("ANIM-%d DLTA offset table is truncated", header.operation)
	}
	separate := header.operation == 7
	var offsets [16]int
	for i := range offsets {
		if i%8 >= planes || i >= 8 && !separate {
			continue
		}
		v := binary.BigEndian.Uint32(delta[i*4:])
		if v != 0 && (v < tableSize || uint64(v) > uint64(len(delta))) {
			return fmt.Errorf("ANIM-%d invalid DLTA offset %d for plane %d", header.operation, v, i%8)
		}
		offsets[i] = int(v)
	}
	// A truncated list must not consume instructions or pixels from the
	// next list. The format permits the lists to appear in any order.
	stream := func(offset int) animDeltaStream {
		if offset == 0 {
			return nil
		}
		end := len(delta)
		for _, other := range offsets {
			if other > offset && other < end {
				end = other
			}
		}
		return delta[offset:end]
	}

	wordBytes := 2
	if header.bits&1 != 0 {
		wordBytes = 4
	}
	for plane := range planes {
		if offsets[plane] == 0 {
			continue
		}
		ops := stream(offsets[plane])
		pixels := &ops
		if separate {
			data := stream(offsets[plane+8])
			pixels = &data
		}
		for x := 0; x < rowBytes; x += wordBytes {
			width := min(wordBytes, rowBytes-x)
			controlBytes, valueBytes := width, width
			if separate {
				// In a short final column ANIM-7 still consumes a full
				// long from the data list. ANIM-8 switches to word coding.
				controlBytes, valueBytes = 1, wordBytes
			}
			column := dst[plane*rowBytes+x:]
			if err := decodeANIMColumn(column, rowStride, height, width, &ops, pixels, controlBytes, valueBytes); err != nil {
				return fmt.Errorf("ANIM-%d plane %d column %d: %w", header.operation, plane, x/wordBytes, err)
			}
		}
	}
	return nil
}

type animDeltaStream []byte

func (s *animDeltaStream) take(n int) ([]byte, error) {
	if len(*s) < n {
		return nil, io.ErrUnexpectedEOF
	}
	b := (*s)[:n]
	*s = (*s)[n:]
	return b, nil
}

func (s *animDeltaStream) number(size int) (uint32, error) {
	b, err := s.take(size)
	if err != nil {
		return 0, err
	}
	switch size {
	case 1:
		return uint32(b[0]), nil
	case 2:
		return uint32(binary.BigEndian.Uint16(b)), nil
	default:
		return binary.BigEndian.Uint32(b), nil
	}
}

func decodeANIMColumn(dst []byte, stride, height, width int, ops, pixels *animDeltaStream, controlBytes, valueBytes int) error {
	opCount, err := ops.number(controlBytes)
	if err != nil {
		return err
	}
	if opCount > uint32(len(*ops)/controlBytes) {
		return io.ErrUnexpectedEOF
	}
	literalBit := uint32(1) << (8*controlBytes - 1)
	row := 0
	for range opCount {
		op, err := ops.number(controlBytes)
		if err != nil {
			return err
		}
		count := op &^ literalBit
		if op == 0 {
			count, err = ops.number(controlBytes)
			if err != nil {
				return err
			}
		}
		if count > uint32(height-row) {
			return fmt.Errorf("row count %d exceeds remaining height %d", count, height-row)
		}
		endRow := row + int(count)
		switch {
		case op == 0:
			value, err := pixels.take(valueBytes)
			if err != nil {
				return err
			}
			for ; row < endRow; row++ {
				copy(dst[row*stride:][:width], value)
			}
		case op&literalBit != 0:
			values, err := pixels.take(int(count) * valueBytes)
			if err != nil {
				return err
			}
			for ; row < endRow; row++ {
				copy(dst[row*stride:][:width], values[:width])
				values = values[valueBytes:]
			}
		default:
			row = endRow
		}
	}
	return nil
}
