// Package bigtiff reads BigTIFF main directories for raster import and orientation.
package bigtiff

import (
	"encoding/binary"
	"errors"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

func Match(b []byte) bool {
	return len(b) >= 4 && (string(b[:4]) == "II+\x00" || string(b[:4]) == "MM\x00+")
}

type File struct {
	Source *io.SectionReader
	Order  binary.ByteOrder
	First  uint64
}

func Open(r io.ReaderAt, size int64) (*File, error) {
	if size > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	var h [16]byte
	f := &File{Source: io.NewSectionReader(r, 0, size), Order: binary.LittleEndian}
	if _, err := f.Source.ReadAt(h[:], 0); err != nil {
		return nil, err
	}
	if h[0] == 'M' {
		f.Order = binary.BigEndian
	}
	if !Match(h[:]) || f.Order.Uint16(h[4:]) != 8 || f.Order.Uint16(h[6:]) != 0 {
		return nil, errors.New("tiff: invalid BigTIFF header")
	}
	f.First = f.Order.Uint64(h[8:])
	if f.First == 0 {
		return nil, errors.New("tiff: missing first directory")
	}
	return f, nil
}

func FirstDirectory(r io.ReaderAt, size int64) (*Directory, error) {
	f, err := Open(r, size)
	if err != nil {
		return nil, err
	}
	return f.Directory(f.First)
}

type Directory struct {
	*File
	Entries []byte
	Next    uint64
}

const EntrySize = 20

func (f *File) Directory(off uint64) (*Directory, error) {
	size := uint64(f.Source.Size())
	if off < 16 || off > size-16 {
		return nil, errors.New("tiff: invalid BigTIFF directory offset")
	}
	var count [8]byte
	if _, err := f.Source.ReadAt(count[:], int64(off)); err != nil {
		return nil, err
	}
	n := f.Order.Uint64(count[:])
	// Match the metadata adapter's entry budget. Check before multiplying
	// or converting a file-supplied count to a machine-sized integer.
	if n > 1<<18 || n > (size-off-16)/EntrySize {
		return nil, errors.New("tiff: invalid BigTIFF directory size")
	}
	b := make([]byte, n*EntrySize+8)
	if _, err := f.Source.ReadAt(b, int64(off+8)); err != nil {
		return nil, err
	}
	return &Directory{f, b[:len(b)-8], f.Order.Uint64(b[len(b)-8:])}, nil
}

// Scalar reads a single inline unsigned value, including LONG8 dimensions.
func (d *Directory) Scalar(e []byte) uint64 {
	if d.Order.Uint64(e[4:]) != 1 {
		return 0
	}
	switch d.Order.Uint16(e[2:]) {
	case 3:
		return uint64(d.Order.Uint16(e[12:]))
	case 4:
		return uint64(d.Order.Uint32(e[12:]))
	case 16:
		return d.Order.Uint64(e[12:])
	}
	return 0
}

func (d *Directory) Orientation() int {
	for b := d.Entries; len(b) > 0; b = b[EntrySize:] {
		if d.Order.Uint16(b) == 274 && d.Order.Uint16(b[2:]) == 3 {
			if v := d.Scalar(b); v >= 1 && v <= 8 {
				return int(v)
			}
		}
	}
	return 0
}
