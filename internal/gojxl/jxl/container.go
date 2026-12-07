package jxl

import (
	"bytes"
	"encoding/binary"
	"io"
)

var containerSig = []byte{0, 0, 0, 0x0c, 'J', 'X', 'L', ' ', 0x0d, 0x0a, 0x87, 0x0a}

// Box is a raw ISOBMFF box from a JPEG XL container.
type Box struct {
	Type string
	Data []byte
}

// Container is the result of splitting a file into its codestream and
// metadata boxes.
type Container struct {
	Codestream  []byte
	Boxes       []Box // non-codestream boxes (Exif, xml, jumb, jbrd, ...)
	Level       int
	joinedBytes uint64
}

// IsJXL reports whether data starts with a JPEG XL signature.
func IsJXL(data []byte) bool {
	return (len(data) >= 2 && data[0] == 0xff && data[1] == 0x0a) || bytes.HasPrefix(data, containerSig)
}

// parseContainer extracts the codestream and validates box framing before any
// decoder allocations. A complete jxlc box and jxlp fragments are exclusive.
func parseContainer(data []byte, maxBytes uint64) (*Container, error) {
	if uint64(len(data)) > maxBytes {
		return nil, ErrLimit
	}
	if len(data) >= 2 && data[0] == 0xff && data[1] == 0x0a {
		return &Container{Codestream: data, Level: 5}, nil
	}
	if !bytes.HasPrefix(data, containerSig) {
		return nil, ErrNotJXL
	}
	c := &Container{Level: 5}
	var parts [][]byte
	var sawJxlc, sawLast bool
	var partBytes uint64
	for pos, boxes := len(containerSig), 0; pos < len(data); boxes++ {
		if boxes >= 1<<16 {
			return nil, ErrLimit
		}
		if len(data)-pos < 8 {
			return nil, io.ErrUnexpectedEOF
		}
		size := uint64(binary.BigEndian.Uint32(data[pos:]))
		typ := string(data[pos+4 : pos+8])
		hdr := 8
		if size == 1 {
			if len(data)-pos < 16 {
				return nil, io.ErrUnexpectedEOF
			}
			size = binary.BigEndian.Uint64(data[pos+8:])
			hdr = 16
		} else if size == 0 {
			size = uint64(len(data) - pos)
		}
		if size < uint64(hdr) {
			return nil, invalid("box %s is smaller than its header", typ)
		}
		if size > uint64(len(data)-pos) {
			return nil, io.ErrUnexpectedEOF
		}
		end := pos + int(size)
		payload := data[pos+hdr : end]
		switch typ {
		case "ftyp":
		case "jxll":
			if len(payload) != 1 {
				return nil, invalid("invalid jxll box size")
			}
			c.Level = int(payload[0])
		case "jxlc":
			if sawJxlc || len(parts) != 0 {
				return nil, invalid("multiple codestreams in JPEG XL container")
			}
			sawJxlc = true
			c.Codestream = payload
		case "jxlp":
			if len(payload) < 4 || sawJxlc || sawLast {
				return nil, invalid("invalid jxlp box")
			}
			index := binary.BigEndian.Uint32(payload)
			if index&0x7fffffff != uint32(len(parts)) {
				return nil, invalid("out-of-order jxlp fragment")
			}
			sawLast = index>>31 != 0
			payload = payload[4:]
			partBytes += uint64(len(payload))
			parts = append(parts, payload)
		default:
			c.Boxes = append(c.Boxes, Box{Type: typ, Data: payload})
		}
		pos = end
	}
	if len(parts) != 0 && !sawLast {
		return nil, io.ErrUnexpectedEOF
	}
	switch len(parts) {
	case 0:
		if !sawJxlc {
			return nil, invalid("no codestream box")
		}
	case 1:
		c.Codestream = parts[0]
	default:
		if partBytes > maxBytes-uint64(len(data)) {
			return nil, ErrLimit
		}
		c.Codestream = bytes.Join(parts, nil)
		c.joinedBytes = partBytes
	}
	return c, nil
}
