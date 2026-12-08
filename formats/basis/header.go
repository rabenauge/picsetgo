package basis

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"slices"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// Version 0x13 stores a packed 77-byte header and 23-byte slice records.
// Field widths follow Binomial's transcoder/basisu_file_headers.h.
const (
	headerSize        = 77
	sliceSize         = 23
	flagETC1S         = 1
	flagFlipped       = 2
	flagAlpha         = 4
	flagExternalBooks = 8
	flagSRGB          = 16
)

func u24(b []byte) uint32 { return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 }

type section struct{ off, size uint32 }

func (s section) valid(end uint32) bool {
	return s.off >= headerSize && s.off <= end && s.size <= end-s.off
}
func (s section) bytes(b []byte) []byte { return b[s.off : s.off+s.size] }

type header struct {
	size                                             uint32
	checksum                                         uint16
	codec                                            byte
	flags                                            uint16
	levels, planes, numEndpoints, numSelectors       int
	descriptors, endpoints, selectors, tables, extra section
}

func parseHeader(b []byte) (header, error) {
	var h header
	if len(b) < headerSize {
		return h, io.ErrUnexpectedEOF
	}
	if string(b[:6]) != Magic {
		return h, errors.New("unsupported Basis file signature, version or header size")
	}
	u16 := binary.LittleEndian.Uint16
	u32 := binary.LittleEndian.Uint32
	if checksum(b[8:headerSize]) != u16(b[6:]) {
		return h, errors.New("invalid Basis header checksum")
	}
	if u32(b[8:]) > imagelimit.MaxBytes-headerSize {
		return h, imagelimit.ErrInputTooLarge
	}
	h.size = headerSize + u32(b[8:])
	h.checksum = u16(b[12:])
	if u24(b[17:]) != 1 || b[23] != 0 {
		return h, errors.New("Basis import requires a single 2D image")
	}
	h.codec = b[20]
	h.flags = u16(b[21:])
	if h.codec > 1 {
		return h, fmt.Errorf("unsupported Basis texture format %d", h.codec)
	}
	if h.flags&flagExternalBooks != 0 {
		return h, errors.New("Basis texture requires an external codebook")
	}
	if h.flags & ^uint16(flagETC1S|flagFlipped|flagAlpha|flagSRGB) != 0 || (h.flags&flagETC1S != 0) != (h.codec == 0) {
		return h, errors.New("invalid Basis header flags")
	}
	h.planes = 1
	if h.codec == 0 && h.flags&flagAlpha != 0 {
		h.planes = 2
	}
	n := int(u24(b[14:]))
	h.levels = n / h.planes
	// Base dimensions are 16-bit. At most sixteen distinct mip levels fit.
	if h.levels < 1 || h.levels > 16 || n%h.planes != 0 {
		return h, errors.New("invalid Basis slice count")
	}
	h.descriptors = section{u32(b[65:]), uint32(n * sliceSize)}
	h.numEndpoints, h.numSelectors = int(u16(b[39:])), int(u16(b[48:]))
	h.endpoints = section{u32(b[41:]), u24(b[45:])}
	h.selectors = section{u32(b[50:]), u24(b[54:])}
	h.tables = section{u32(b[57:]), u32(b[61:])}
	h.extra = section{u32(b[69:]), u32(b[73:])}
	if !h.descriptors.valid(h.size) || (h.extra.size != 0 && !h.extra.valid(h.size)) {
		return h, errors.New("invalid Basis descriptor or extended data range")
	}
	if h.codec == 0 {
		if h.numEndpoints == 0 || h.numSelectors == 0 {
			return h, errors.New("missing ETC1S codebook")
		}
		for _, s := range []section{h.endpoints, h.selectors, h.tables} {
			if s.size == 0 || !s.valid(h.size) {
				return h, errors.New("invalid ETC1S codebook or table range")
			}
		}
	} else if h.endpoints.size != 0 || h.selectors.size != 0 || h.tables.size != 0 {
		return h, errors.New("unexpected ETC1S data in UASTC file")
	}
	return h, nil
}

type sliceDesc struct {
	width, height int
	data          section
}

func (h header) slice(b []byte, i int) (sliceDesc, error) {
	var d sliceDesc
	if u24(b) != 0 || int(b[3]) != i/h.planes {
		return d, errors.New("invalid Basis image or mipmap index")
	}
	if b[4]&^byte(3) != 0 || (h.codec == 0 && (b[4]&1 != 0) != (i%h.planes == 1)) {
		return d, errors.New("invalid Basis slice flags")
	}
	u16 := binary.LittleEndian.Uint16
	d.width, d.height = int(u16(b[5:])), int(u16(b[7:]))
	if err := imagelimit.Dimensions(d.width, d.height); err != nil {
		return d, err
	}
	cols, rows := (d.width+3)/4, (d.height+3)/4
	if int(u16(b[9:])) != cols || int(u16(b[11:])) != rows {
		return d, errors.New("invalid Basis slice block dimensions")
	}
	d.data = section{binary.LittleEndian.Uint32(b[13:]), binary.LittleEndian.Uint32(b[17:])}
	if d.data.size == 0 || !d.data.valid(h.size) || (h.codec == 1 && d.data.size != uint32(cols*rows*16)) {
		return d, errors.New("invalid Basis slice data range")
	}
	return d, nil
}

func (h header) readSlices(b []byte) ([]sliceDesc, error) {
	records := h.descriptors.bytes(b)
	regions := []section{h.descriptors}
	for _, s := range []section{h.extra, h.endpoints, h.selectors, h.tables} {
		if s.size != 0 {
			regions = append(regions, s)
		}
	}
	descs := make([]sliceDesc, h.planes*h.levels)
	for i := range descs {
		d, err := h.slice(records[i*sliceSize:], i)
		if err != nil {
			return nil, err
		}
		descs[i] = d
		base := descs[0]
		level := i / h.planes
		if h.levels > bits.Len(uint(max(base.width, base.height))) || d.width != max(1, base.width>>level) || d.height != max(1, base.height>>level) {
			return nil, errors.New("inconsistent Basis mipmap dimensions")
		}
		regions = append(regions, d.data)
	}
	slices.SortFunc(regions, func(a, b section) int { return int(a.off) - int(b.off) })
	for i := 1; i < len(regions); i++ {
		if regions[i-1].off+regions[i-1].size > regions[i].off {
			return nil, errors.New("overlapping Basis data ranges")
		}
	}
	return descs, nil
}

// Basis uses the non-reflected 0x1021 polynomial, initialized and finalized
// with all bits set (CRC-16/GENIBUS).
var crcTable = func() (out [256]uint16) {
	for i := range out {
		n := uint16(i) << 8
		for range 8 {
			if n&0x8000 != 0 {
				n = n<<1 ^ 0x1021
			} else {
				n <<= 1
			}
		}
		out[i] = n
	}
	return
}()

func checksum(b []byte) uint16 {
	crc := uint16(0xffff)
	for _, v := range b {
		crc = crc<<8 ^ crcTable[byte(crc>>8)^v]
	}
	return ^crc
}
