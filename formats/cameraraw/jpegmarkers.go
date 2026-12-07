package cameraraw

import (
	"encoding/binary"
	"fmt"
	"io"
)

// jpegMarkers walks length-delimited metadata and frame headers before SOS.
type jpegMarkers struct {
	s        *source
	off, end int64
	count    int
}

func (it *jpegMarkers) next() (marker byte, start, size int64, err error) {
	for it.off+2 <= it.end {
		if it.count >= 4096 {
			return 0, 0, 0, ErrLimit
		}
		it.count++
		b, err := it.s.read(it.off, min(4, it.end-it.off))
		if err != nil {
			return 0, 0, 0, err
		}
		if b[0] != 255 {
			return 0, 0, 0, fmt.Errorf("invalid JPEG marker at %d", it.off)
		}
		switch b[1] {
		case 0xda, 0xd9:
			return 0, 0, 0, io.EOF
		case 0xff:
			it.off++
			continue
		}
		if len(b) < 4 {
			return 0, 0, 0, io.ErrUnexpectedEOF
		}
		n := int64(binary.BigEndian.Uint16(b[2:]))
		if n < 2 || n > it.end-it.off-2 {
			return 0, 0, 0, io.ErrUnexpectedEOF
		}
		start = it.off + 4
		it.off += 2 + n
		return b[1], start, n - 2, nil
	}
	return 0, 0, 0, io.ErrUnexpectedEOF
}

// Include padded component planes, any progressive int32 DCT coefficients,
// and the standard decoder's optional RGB/CMYK output conversion.
func jpegWorkBytes(s *source) (int64, error) {
	it := jpegMarkers{s: s, off: 2, end: s.size}
	for {
		marker, start, size, err := it.next()
		if err != nil {
			return 0, err
		}
		if marker != 0xc0 && marker != 0xc1 && marker != 0xc2 {
			continue
		}
		if size < 9 || size > 18 {
			return 0, fmt.Errorf("invalid JPEG frame length %d", size)
		}
		h, err := s.read(start, size)
		if err != nil {
			return 0, err
		}
		count := int(h[5])
		if (count != 1 && count != 3 && count != 4) || len(h) != 6+3*count {
			return 0, fmt.Errorf("invalid JPEG components")
		}
		width, height := int64(binary.BigEndian.Uint16(h[3:])), int64(binary.BigEndian.Uint16(h[1:]))
		var maxH, maxV, blocks int64
		for i := 0; i < count; i++ {
			hv := h[7+3*i]
			hs, vs := int64(hv>>4), int64(hv&15)
			if count == 1 {
				hs, vs = 1, 1
			}
			if hs < 1 || hs > 4 || vs < 1 || vs > 4 {
				return 0, fmt.Errorf("invalid JPEG sampling factors")
			}
			maxH, maxV = max(maxH, hs), max(maxV, vs)
			blocks += hs * vs
		}
		cols, rows := (width+8*maxH-1)/(8*maxH), (height+8*maxV-1)/(8*maxV)
		cost := cols * rows * blocks * 64
		if marker == 0xc2 {
			cost *= 5
		}
		if count > 1 {
			cost += width * height * 4
		}
		return cost, nil
	}
}
