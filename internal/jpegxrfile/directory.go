// Package jpegxrfile implements the common framing of a JPEG XR image directory.
package jpegxrfile

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	Magic       = "II\xbc"
	StreamMagic = "WMPHOTO\x00"
	HeaderSize  = 8
	EntrySize   = 12

	PixelFormat = 0xbc01
	Orientation = 0xbc02
	Width       = 0xbc80
	Height      = 0xbc81
	ImageOffset = 0xbcc0
	ImageLength = 0xbcc1
	AlphaOffset = 0xbcc2
	AlphaLength = 0xbcc3
	ImageBands  = 0xbcc4
	AlphaBands  = 0xbcc5
)

type Directory struct {
	Entries []byte
	Next    uint32
}

// ReadDirectory reads the IFD entries and next link without dereferencing any
// tag values. The offsets are relative to the beginning of the file.
func ReadDirectory(source io.ReaderAt, offset, limit int64) (Directory, error) {
	if offset&1 != 0 || offset < HeaderSize || offset > limit-2 {
		return Directory{}, errors.New("invalid JPEG XR IFD offset")
	}
	var countBytes [2]byte
	if _, err := source.ReadAt(countBytes[:], offset); err != nil {
		return Directory{}, fmt.Errorf("JPEG XR IFD entry count: %w", err)
	}
	count := int(binary.LittleEndian.Uint16(countBytes[:]))
	if count == 0 {
		return Directory{}, errors.New("empty JPEG XR IFD")
	}
	size := count*EntrySize + 4
	if int64(size) > limit-offset-2 {
		return Directory{}, errors.New("JPEG XR IFD extends beyond the input")
	}
	data := make([]byte, size)
	if _, err := source.ReadAt(data, offset+2); err != nil {
		return Directory{}, fmt.Errorf("JPEG XR IFD entries: %w", err)
	}
	return Directory{Entries: data[:size-4], Next: binary.LittleEndian.Uint32(data[size-4:])}, nil
}
