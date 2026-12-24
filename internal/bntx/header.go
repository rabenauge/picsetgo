// Package bntx reads the Nintendo Switch texture directory without decoding pixels.
package bntx

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type ReadFunc func(off int64, n int) ([]byte, error)

type Directory struct {
	read                   ReadFunc
	order                  binary.ByteOrder
	table, size, dataBlock int64
	Count                  int
	Version                uint32
	ByteOrder              string
}

func Open(read ReadFunc) (*Directory, error) {
	h, err := read(0, 0x38)
	if err != nil {
		return nil, err
	}
	if string(h[:8]) != "BNTX\x00\x00\x00\x00" || (string(h[32:36]) != "NX  " && string(h[32:36]) != "NX\x00\x00") {
		return nil, errors.New("invalid or unsupported BNTX target")
	}
	d := &Directory{read: read}
	switch string(h[12:14]) {
	case "\xff\xfe":
		d.order, d.ByteOrder = binary.LittleEndian, "little"
	case "\xfe\xff":
		d.order, d.ByteOrder = binary.BigEndian, "big"
	default:
		return nil, errors.New("invalid BNTX byte order")
	}
	d.Version = d.order.Uint32(h[8:])
	d.size = int64(d.order.Uint32(h[28:]))
	d.Count = int(d.order.Uint32(h[36:]))
	d.table = int64(d.order.Uint64(h[40:]))
	d.dataBlock = int64(d.order.Uint64(h[48:]))
	if d.dataBlock != 0 && !d.contains(d.dataBlock, 16) {
		return nil, errors.New("invalid BNTX data block")
	}
	if d.Count <= 0 || d.Count > 65535 || !d.contains(d.table, 8*d.Count) {
		return nil, errors.New("invalid BNTX texture table")
	}
	return d, nil
}

func (d *Directory) contains(off int64, n int) bool {
	return off >= 0x38 && off <= d.size-int64(n)
}

func (d *Directory) window(off int64, n int) ([]byte, error) {
	if !d.contains(off, n) {
		return nil, io.ErrUnexpectedEOF
	}
	return d.read(off, n)
}

type Texture struct {
	Name, Swizzle                      string
	Width, Height, Depth, Layers       int
	ID, Type, Layout, Alignment, Flags uint32
	Samples, TileMode                  uint16
	Dimension                          byte
	Channels                           [4]byte
	Offsets                            []int64
	Stride                             int64
}

func (d *Directory) Texture(index int) (Texture, error) {
	var t Texture
	if index < 0 || index >= d.Count {
		return t, fmt.Errorf("BNTX texture index %d outside 0–%d", index, d.Count-1)
	}
	b, err := d.window(d.table+int64(index)*8, 8)
	if err != nil {
		return t, err
	}
	o := d.order
	h, err := d.window(int64(o.Uint64(b)), 0x78)
	if err != nil {
		return t, err
	}
	if string(h[:4]) != "BRTI" {
		return t, errors.New("missing BNTX texture descriptor")
	}
	t.Flags = uint32(h[16])
	t.Dimension = h[17]
	t.TileMode = o.Uint16(h[18:])
	levels := int(o.Uint16(h[22:]))
	t.Samples = o.Uint16(h[24:])
	t.ID = o.Uint32(h[28:])
	t.Width, t.Height = int(o.Uint32(h[36:])), int(o.Uint32(h[40:]))
	t.Depth, t.Layers = int(o.Uint32(h[44:])), int(o.Uint32(h[48:]))
	t.Layout = o.Uint32(h[52:])
	size := int64(o.Uint32(h[80:]))
	t.Alignment = o.Uint32(h[84:])
	t.Type = uint32(h[92])
	if err := imagelimit.Dimensions(t.Width, t.Height); err != nil {
		return t, err
	}
	if t.Depth <= 0 || t.Depth > imagelimit.MaxPixels || levels == 0 || levels > bits.Len(uint(max(t.Width, t.Height, t.Depth))) ||
		t.Layers <= 0 || t.Layers > 65535 || size == 0 || size%int64(t.Layers) != 0 {
		return t, errors.New("invalid BNTX layer or mip layout")
	}
	if (t.Type == 3 || t.Type == 8) && (t.Layers%6 != 0 || t.Width != t.Height) {
		return t, errors.New("invalid BNTX cubemap")
	}
	ch := o.Uint32(h[88:])
	var swizzle [4]byte
	for i := range t.Channels {
		c := byte(ch >> (8 * i))
		if c > 5 {
			return t, errors.New("invalid BNTX channel selector")
		}
		t.Channels[i], swizzle[i] = c, "01rgba"[c]
	}
	t.Swizzle = string(swizzle[:])
	if name := int64(o.Uint64(h[96:])); name != 0 {
		b, err = d.window(name, 2)
		if err != nil {
			return t, err
		}
		n := int(o.Uint16(b))
		if n > 4096 {
			return t, errors.New("BNTX texture name too long")
		}
		b, err = d.window(name+2, n)
		if err != nil {
			return t, err
		}
		t.Name = strings.TrimRight(string(b), "\x00")
	}
	b, err = d.window(int64(o.Uint64(h[112:])), levels*8)
	if err != nil {
		return t, err
	}
	t.Stride = size / int64(t.Layers)
	t.Offsets = make([]int64, levels)
	for i := range levels {
		p := int64(o.Uint64(b[8*i:]))
		if i == 0 {
			if p < max(0x38, d.dataBlock+16) || p > d.size-size {
				return t, errors.New("invalid BNTX image range")
			}
		} else if p <= t.Offsets[i-1] || p >= t.Offsets[0]+t.Stride {
			return t, errors.New("invalid BNTX mip offset")
		}
		t.Offsets[i] = p
	}
	return t, nil
}

func (t Texture) Array() (size, faces int) {
	if t.Type == 3 || t.Type == 8 {
		return t.Layers / 6, 6
	}
	return t.Layers, 1
}
