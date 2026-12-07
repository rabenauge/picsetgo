package blp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/bits"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const (
	magic1       = "BLP1"
	magic2       = "BLP2"
	paletteBytes = 256 * 4
)

type region struct{ offset, size int64 }

type header struct {
	version, encoding         string
	width, height, alphaDepth int
	tableEnd                  int64
	mips                      [16]region
	mipCount                  int
}

func (h header) minDataOffset() int64 {
	if h.version == magic1 && h.encoding == "JPEG" {
		return h.tableEnd + 4 // shared header length, followed by its bytes
	}
	return h.tableEnd + paletteBytes
}

func readHeader(r io.Reader) (header, error) {
	var h header
	var b [156]byte
	if r == nil {
		return h, errors.New("nil BLP reader")
	}
	if _, err := io.ReadFull(r, b[:4]); err != nil {
		return h, err
	}
	h.version = string(b[:4])
	var table int
	switch h.version {
	case magic1:
		table = 28
	case magic2:
		table = 20
	default:
		return h, errors.New("missing BLP1 or BLP2 signature")
	}
	h.tableEnd = int64(table + 128)
	if _, err := io.ReadFull(r, b[4:h.tableEnd]); err != nil {
		return h, fmt.Errorf("read %s header: %w", h.version, err)
	}
	word := func(off int) uint32 { return binary.LittleEndian.Uint32(b[off:]) }
	h.width, h.height = int(word(12)), int(word(16))
	if err := imagelimit.Dimensions(h.width, h.height); err != nil {
		return h, err
	}
	if h.version == magic1 {
		h.alphaDepth = int(word(8))
		switch word(4) {
		case 0:
			h.encoding = "JPEG"
		case 1:
			h.encoding = "Paletted"
		default:
			return h, fmt.Errorf("unsupported BLP1 compression %d", word(4))
		}
	} else {
		if word(4) != 1 {
			return h, fmt.Errorf("unsupported BLP2 type %d", word(4))
		}
		h.alphaDepth = int(b[9])
		switch b[8] {
		case 0:
			h.encoding = "JPEG"
		case 1:
			h.encoding = "Paletted"
		case 2:
			h.encoding = blockEncoding(b[10], b[9])
			if h.encoding == "" {
				return h, fmt.Errorf("unsupported BLP2 block encoding %d with alpha depth %d", b[10], b[9])
			}
		case 3, 4:
			h.encoding = "BGRA"
		default:
			return h, fmt.Errorf("unsupported BLP2 color encoding %d", b[8])
		}
	}
	// The offset and size tables locate each level independently. Some
	// writers leave the mipmap flag unset or share data between levels.
	if h.encoding == "JPEG" && h.alphaDepth != 0 && h.alphaDepth != 8 {
		return h, fmt.Errorf("unsupported BLP JPEG alpha depth %d", h.alphaDepth)
	}
	for i := range min(len(h.mips), bits.Len(uint(max(h.width, h.height)))) {
		m := region{int64(word(table + 4*i)), int64(word(table + 64 + 4*i))}
		if m.size == 0 && i != 0 {
			continue
		}
		if m.offset < h.minDataOffset() || m.size == 0 || m.offset+m.size > imagelimit.MaxBytes {
			return h, fmt.Errorf("invalid %s mipmap %d offset or size", h.version, i)
		}
		if h.encoding != "JPEG" {
			required, err := rasterSize(h.encoding, max(1, h.width>>i), max(1, h.height>>i), h.alphaDepth)
			if err != nil {
				return h, err
			}
			if int64(required) > m.size {
				return h, fmt.Errorf("%s mipmap %d needs %d bytes, declares %d", h.version, i, required, m.size)
			}
		}
		h.mips[i] = m
		h.mipCount++
	}
	return h, nil
}

func blockEncoding(preferred, depth byte) string {
	switch preferred {
	case 0:
		return "DXT1"
	case 1:
		return "DXT3"
	case 7:
		return "DXT5"
	case 11:
		return "BC5"
	case 8: // Unspecified preferred pixel format.
		switch depth {
		case 0, 1:
			return "DXT1"
		case 4:
			return "DXT3"
		case 8:
			return "DXT5"
		}
	}
	return ""
}
