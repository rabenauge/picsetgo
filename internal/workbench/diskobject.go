// Package workbench locates serialized Amiga icon sections without decoding pixels.
package workbench

import (
	"bytes"
	"encoding/binary"
	"errors"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// Image is a planar Image record including the serialized bitmap.
type Image struct{ Offset, Size, Width, Height, Depth int }

// Tail records the serialized sections following a DiskObject.
// Text and image byte slices borrow the original data.
type Tail struct {
	Images                  [2]Image
	DefaultTool, ToolWindow []byte

	ToolTypes     [][]byte
	ImageEnd, End int
}

// ReadTail follows serialized presence fields. Stored pointers are memory
// addresses, not offsets into the file. No text or raster signature scanning.
func ReadTail(data []byte) (tail Tail, err error) {
	if len(data) < 78 {
		return tail, errors.New("truncated DiskObject")
	}
	pos := 78
	advance := func(n int) error {
		if n < 0 || n > len(data)-pos {
			return errors.New("truncated serialized DiskObject data")
		}
		pos += n
		return nil
	}
	present := func(off int) bool { return binary.BigEndian.Uint32(data[off:off+4]) != 0 }
	hasDrawer := present(66)
	if hasDrawer {
		if err = advance(56); err != nil {
			return tail, err
		}
	}
	flags := binary.BigEndian.Uint16(data[16:18])
	images := [2]bool{present(22) || flags&4 != 0, present(26) || flags&3 == 2}
	for i, hasImage := range images {
		if !hasImage {
			continue
		}
		if len(data)-pos < 20 {
			return tail, errors.New("truncated serialized icon Image")
		}
		w, h, depth := int(binary.BigEndian.Uint16(data[pos+4:])), int(binary.BigEndian.Uint16(data[pos+6:])), int(binary.BigEndian.Uint16(data[pos+8:]))
		if w < 1 || h < 1 || depth > 8 {
			return tail, errors.New("invalid serialized icon Image dimensions/depth")
		}
		n, err := imagelimit.Bytes((w+15)/16, 2, h, depth)
		if err != nil {
			return tail, err
		}
		tail.Images[i] = Image{Offset: pos, Size: 20 + n, Width: w, Height: h, Depth: depth}
		if err = advance(20); err != nil {
			return tail, err
		}
		if err = advance(n); err != nil {
			return tail, err
		}
	}
	tail.ImageEnd = pos
	readString := func() ([]byte, error) {
		if len(data)-pos < 4 {
			return nil, errors.New("truncated icon string length")
		}
		n := uint64(binary.BigEndian.Uint32(data[pos : pos+4]))
		pos += 4
		if n == 0 || n > uint64(len(data)-pos) {
			return nil, errors.New("invalid or truncated icon string")
		}
		s := data[pos : pos+int(n)]
		pos += int(n)
		if s[len(s)-1] != 0 {
			return nil, errors.New("unterminated icon string")
		}
		return bytes.TrimRight(s, "\x00"), nil
	}
	if present(50) {
		if tail.DefaultTool, err = readString(); err != nil {
			return tail, err
		}
	}
	if present(54) {
		if len(data)-pos < 4 {
			return tail, errors.New("truncated ToolTypes table")
		}
		size := uint64(binary.BigEndian.Uint32(data[pos : pos+4]))
		pos += 4
		if size < 4 || size%4 != 0 {
			return tail, errors.New("invalid ToolTypes table size")
		}
		count := size/4 - 1
		if count > 65536 {
			return tail, errors.New("too many icon ToolTypes")
		}
		if count > uint64((len(data)-pos)/5) {
			return tail, errors.New("truncated ToolTypes table")
		}
		if _, err = imagelimit.Bytes(int(count), 24); err != nil {
			return tail, err
		}
		for range int(count) {
			s, e := readString()
			if e != nil {
				return tail, e
			}
			tail.ToolTypes = append(tail.ToolTypes, s)
		}
	}
	if present(70) {
		if tail.ToolWindow, err = readString(); err != nil {
			return tail, err
		}
	}
	if hasDrawer && data[47] == 1 {
		if err = advance(6); err != nil {
			return tail, err
		}
	}
	tail.End = pos
	return tail, nil
}
