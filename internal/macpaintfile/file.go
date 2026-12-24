// Package macpaintfile validates MacPaint data forks without rendering pixels.
package macpaintfile

import (
	"encoding/binary"
	"errors"
	"io"
)

const (
	Width      = 576
	Height     = 720
	HeaderSize = 512
	MinSize    = HeaderSize + 2*Height
)

type File struct {
	Version  int
	Offset   int
	Patterns []byte
	Raster   []byte
}

// Parse locates the data fork. Limit PackBits to the declared fork so
// padding and resource data cannot complete a truncated image.
func Parse(data []byte) (File, error) {
	var f File
	if len(data) < MinSize {
		return f, io.ErrUnexpectedEOF
	}
	be := binary.BigEndian
	if data[0] == 0 && data[1] > 0 && data[1] <= 63 && string(data[65:69]) == "PNTG" {
		secondary := int(be.Uint16(data[120:]))
		f.Offset = 128 + (secondary+127)&^127
		n := be.Uint32(data[83:])
		if f.Offset > len(data) || n < MinSize || uint64(n) > uint64(len(data)-f.Offset) {
			return f, errors.New("invalid MacBinary data fork")
		}
		data = data[f.Offset:][:n]
	}
	v := be.Uint32(data)
	if v != 0 && v != 2 {
		return f, errors.New("unsupported MacPaint version")
	}
	f.Version = int(v)
	if v == 2 {
		f.Patterns = data[4:308]
	}
	f.Raster = data[HeaderSize:]
	return f, nil
}

// Walk checks each row independently. A nil callback skips expansion.
func (f File) Walk(emit func(int, []byte)) error {
	var row [Width / 8]byte
	src := f.Raster
	for y := range Height {
		for x := 0; x < len(row); {
			if len(src) == 0 {
				return io.ErrUnexpectedEOF
			}
			op := int(int8(src[0]))
			src = src[1:]
			if op == -128 {
				continue
			}
			n := 1 + op
			if op < 0 {
				n = 1 - op
			}
			if n > len(row)-x {
				return errors.New("MacPaint packet exceeds scanline")
			}
			if op >= 0 {
				if len(src) < n {
					return io.ErrUnexpectedEOF
				}
				if emit != nil {
					copy(row[x:], src[:n])
				}
				src = src[n:]
			} else {
				if len(src) == 0 {
					return io.ErrUnexpectedEOF
				}
				if emit != nil {
					for i := range n {
						row[x+i] = src[0]
					}
				}
				src = src[1:]
			}
			x += n
		}
		if emit != nil {
			emit(y, row[:])
		}
	}
	// Bare files may contain block padding.
	if len(src) > 511 {
		return errors.New("excess data after MacPaint raster")
	}
	for _, b := range src {
		if b != 0 && b != 128 {
			return errors.New("unexpected data after MacPaint raster")
		}
	}
	return nil
}

func Match(data []byte) bool {
	f, err := Parse(data)
	return err == nil && f.Walk(nil) == nil
}
