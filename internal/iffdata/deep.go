package iffdata

import (
	"encoding/binary"
	"errors"
)

// Deep describes the first DEEP bitmap. DLOC overrides the display size
// for the pixel data, but leaves the original canvas dimensions intact.
type Deep struct {
	PageWidth, PageHeight, Width, Height int
	X, Y                                 int
	XAspect, YAspect                     byte
	Compression                          int
	Elements                             []Element
	PixelBytes                           int
	Table                                []byte
	local                                bool
}

type Element struct {
	Type, Bits, Offset int
}

// Limit the number of descriptors read from an untrusted DPEL chunk.
const MaxElements = 64

func (d *Deep) Header(id string, b []byte) error {
	be := binary.BigEndian
	switch id {
	case "DGBL":
		if len(b) < 8 {
			return errors.New("short DEEP DGBL")
		}
		d.PageWidth, d.PageHeight = int(be.Uint16(b)), int(be.Uint16(b[2:]))
		if !d.local {
			d.Width, d.Height = d.PageWidth, d.PageHeight
		}
		d.Compression = int(be.Uint16(b[4:]))
		d.XAspect, d.YAspect = b[6], b[7]
	case "DLOC":
		if len(b) < 8 {
			return errors.New("short DEEP DLOC")
		}
		d.Width, d.Height = int(be.Uint16(b)), int(be.Uint16(b[2:]))
		d.X, d.Y = int(int16(be.Uint16(b[4:]))), int(int16(be.Uint16(b[6:])))
		d.local = true
	case "DPEL":
		if len(b) < 4 {
			return errors.New("short DEEP DPEL")
		}
		n := be.Uint32(b)
		if n == 0 || n > MaxElements || int(n)*4+4 != len(b) {
			return errors.New("invalid DEEP element count")
		}
		d.Elements = make([]Element, n)
		bits := 0
		for i := range d.Elements {
			b = b[4:]
			depth := int(be.Uint16(b[2:]))
			if depth == 0 {
				return errors.New("empty DEEP pixel element")
			}
			d.Elements[i] = Element{int(be.Uint16(b)), depth, bits}
			bits += depth
		}
		d.PixelBytes = (bits + 7) / 8
	case "TVDC":
		if len(b) < 32 {
			return errors.New("short DEEP TVDC")
		}
		d.Table = b[:32]
	}
	return nil
}

// Channel returns the RGBA index or -1 for an auxiliary element.
func (e Element) Channel() int {
	switch e.Type {
	case 1, 2, 3, 4:
		return e.Type - 1
	case 11, 17:
		return 3 // Opacity or TVPaint premultiplied alpha
	}
	return -1
}

// Premultiplied reports TVPaint's associated alpha element.
func (d *Deep) Premultiplied() bool {
	for _, e := range d.Elements {
		if e.Type == 17 {
			return true
		}
	}
	return false
}
