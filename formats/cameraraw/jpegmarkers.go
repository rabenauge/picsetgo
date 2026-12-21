package cameraraw

import (
	"encoding/binary"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/internal/previewcodec/jpegcodec"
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
		cost, err := jpegcodec.PlaneBytes(h)
		if err != nil {
			return 0, err
		}
		if marker == 0xc2 {
			cost *= 5
		}
		if h[5] > 1 {
			width, height := int64(binary.BigEndian.Uint16(h[3:])), int64(binary.BigEndian.Uint16(h[1:]))
			cost += width * height * 4
		}
		return cost, nil
	}
}
