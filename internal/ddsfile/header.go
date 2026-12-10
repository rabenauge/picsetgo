// Package ddsfile parses the fixed DirectDraw Surface headers without
// interpreting or allocating pixel data.
package ddsfile

import (
	"encoding/binary"
	"errors"
	"io"
)

const (
	Magic       = "DDS "
	HeaderSize  = 128 // Includes the four-byte file identifier.
	DX10End     = 148
	FourCCFlag  = 0x4
	PitchFlag   = 0x8
	HeightFlag  = 0x2
	LinearFlag  = 0x80000
	DepthFlag   = 0x800000
	CubeFlag    = 0x200
	CubeFaces   = 0xfc00
	VolumeFlag  = 0x200000
	DX10Cube    = 0x4
	Dimension1D = 2
	Dimension2D = 3
	Dimension3D = 4
)

var little = binary.LittleEndian

type Header struct {
	Flags, Width, Height, Depth, MipmapCount uint32
	PitchOrLinearSize                        uint32
	Caps, Caps2                              uint32
	PixelFlags, BitsPerPixel                 uint32
	FourCC                                   string
	Masks                                    [4]uint32
	DX10                                     *DX10Header
}

type DX10Header struct {
	Format, Dimension, MiscFlag, ArraySize, MiscFlags2 uint32
}

func hasDX10(b []byte) bool {
	return little.Uint32(b[80:84])&FourCCFlag != 0 && string(b[84:88]) == "DX10"
}

// ParseHeader checks the fixed header sizes and retains their declared values.
// Callers choose which resource layouts and formats they support.
func ParseHeader(b []byte) (Header, error) {
	var h Header
	if len(b) < 4 || string(b[:4]) != Magic {
		return h, errors.New("not a DDS image")
	}
	if len(b) < HeaderSize {
		return h, errors.New("truncated DDS header")
	}
	u := func(at int) uint32 { return little.Uint32(b[at:]) }
	if u(4) != 124 {
		return h, errors.New("invalid DDS header size")
	}
	if u(76) != 32 {
		return h, errors.New("unsupported DDS pixel format size")
	}
	h.Flags, h.Width, h.Height, h.Depth = u(8), u(16), u(12), u(24)
	h.PitchOrLinearSize, h.MipmapCount = u(20), u(28)
	h.Caps, h.Caps2 = u(108), u(112)
	h.PixelFlags, h.BitsPerPixel = u(80), u(88)
	if h.PixelFlags&FourCCFlag != 0 {
		h.FourCC = string(b[84:88])
	}
	for i := range h.Masks {
		h.Masks[i] = u(92 + i*4)
	}
	if h.FourCC == "DX10" {
		if len(b) < DX10End {
			return h, errors.New("truncated DDS DX10 header")
		}
		h.DX10 = &DX10Header{
			Format: u(128), Dimension: u(132), MiscFlag: u(136),
			ArraySize: u(140), MiscFlags2: u(144),
		}
	}
	return h, nil
}

// ReadHeader stops at the last header byte and returns the original bytes,
// including the file identifier.
func ReadHeader(r io.Reader) (Header, []byte, error) {
	if r == nil {
		return Header{}, nil, errors.New("picsetgo: nil reader")
	}
	var b [DX10End]byte
	n, err := ReadFull(r, b[:HeaderSize])
	if err == nil && string(b[:4]) == Magic && hasDX10(b[:HeaderSize]) {
		m, readErr := ReadFull(r, b[n:])
		n += m
		err = readErr
	}
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return Header{}, nil, err
	}
	h, err := ParseHeader(b[:n])
	return h, b[:n], err
}

// ReadFull retains a transport error delivered with the final requested bytes.
func ReadFull(r io.Reader, dst []byte) (int, error) {
	n, stalled := 0, 0
	for n < len(dst) {
		count, err := r.Read(dst[n:])
		n += count
		if err == io.EOF && n == len(dst) {
			return n, nil
		}
		if err == io.EOF && n != 0 {
			return n, io.ErrUnexpectedEOF
		}
		if err != nil {
			return n, err
		}
		if count == 0 {
			stalled++
			if stalled == 100 {
				return n, io.ErrNoProgress
			}
		} else {
			stalled = 0
		}
	}
	return n, nil
}
